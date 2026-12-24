package rag

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Embedding request tuning. Each attempt gets its own timeout so a hung server
// cannot stall an indexing run forever, and a bounded retry rides out a
// transient blip without masking a hard failure.
const (
	embedTimeout     = 120 * time.Second
	embedMaxAttempts = 3
	embedBaseBackoff = 200 * time.Millisecond
	maxEmbedResponse = 64 << 20 // an embedding batch reply is large but bounded
)

// errEmbedBatchUnsupported marks a server that does not implement the batch
// embeddings endpoint. The caller falls back to one request per input instead
// of failing the whole run.
var errEmbedBatchUnsupported = errors.New("local LLM: batch embeddings endpoint unavailable")

// LLMClient is a minimal client for a local LLM server that speaks the Ollama
// HTTP API (Ollama itself, or any project that implements the same
// /api/embeddings, /api/embed, /api/generate and /api/tags endpoints).
type LLMClient struct {
	BaseURL    string
	HTTPClient *http.Client
}

// NewLLMClient builds a client. The shared HTTP client carries no global
// timeout so a long streamed generation is not cut off; the embedding calls
// apply their own per-request deadline instead.
func NewLLMClient(baseURL string) *LLMClient {
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	return &LLMClient{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: &http.Client{Timeout: 0},
	}
}

type embeddingResponse struct {
	Embedding []float32 `json:"embedding"`
}

type embedBatchResponse struct {
	Embeddings [][]float32 `json:"embeddings"`
	Error      string      `json:"error"`
}

// Embed returns the embedding vector for a prompt, using the given model. A
// transient failure is retried with bounded backoff; each attempt has an
// explicit timeout.
func (c *LLMClient) Embed(ctx context.Context, model, prompt string) ([]float32, error) {
	data, _, err := c.postJSON(ctx, "/api/embeddings", map[string]any{"model": model, "prompt": prompt}, embedTimeout)
	if err != nil {
		return nil, err
	}
	var res embeddingResponse
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, err
	}
	return res.Embedding, nil
}

// EmbedBatch embeds several inputs in one request through the /api/embed
// endpoint. When the server does not implement it, it returns
// errEmbedBatchUnsupported so the caller can fall back to Embed. The number of
// returned vectors always equals the number of inputs.
func (c *LLMClient) EmbedBatch(ctx context.Context, model string, inputs []string) ([][]float32, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	data, status, err := c.postJSON(ctx, "/api/embed", map[string]any{"model": model, "input": inputs}, embedTimeout)
	if err != nil {
		if status == http.StatusNotFound || status == http.StatusMethodNotAllowed {
			return nil, errEmbedBatchUnsupported
		}
		return nil, err
	}
	var res embedBatchResponse
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, err
	}
	if res.Error != "" {
		return nil, fmt.Errorf("local LLM: %s", res.Error)
	}
	// A 200 response that carries no vector array means the server accepted the
	// request but does not actually implement the batch contract (an older
	// build, or a proxy). Treat it like a missing endpoint so the caller can
	// fall back, rather than failing the whole run.
	if len(res.Embeddings) == 0 {
		return nil, errEmbedBatchUnsupported
	}
	if len(res.Embeddings) != len(inputs) {
		return nil, fmt.Errorf("local LLM: batch embed returned %d vectors for %d inputs", len(res.Embeddings), len(inputs))
	}
	return res.Embeddings, nil
}

// postJSON sends a JSON body and returns the reply and the last HTTP status. It
// retries a transient failure (a transport error, 429, or 5xx) with bounded
// backoff and stops immediately on a non-retryable status. A request that
// cannot even be constructed is returned straight away.
func (c *LLMClient) postJSON(ctx context.Context, path string, payload any, timeout time.Duration) ([]byte, int, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	var lastErr error
	status := 0
	for attempt := 0; attempt < embedMaxAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, status, ctx.Err()
			case <-time.After(embedBaseBackoff << (attempt - 1)):
			}
		}
		reqCtx, cancel := ctx, func() {}
		if timeout > 0 {
			reqCtx, cancel = context.WithTimeout(ctx, timeout)
		}
		req, rerr := http.NewRequestWithContext(reqCtx, http.MethodPost, c.BaseURL+path, bytes.NewReader(body))
		if rerr != nil {
			cancel()
			return nil, 0, rerr
		}
		req.Header.Set("Content-Type", "application/json")
		resp, derr := c.do(req)
		if derr != nil {
			cancel()
			if ctx.Err() != nil {
				return nil, status, ctx.Err()
			}
			lastErr = derr
			continue
		}
		data, rerr := io.ReadAll(io.LimitReader(resp.Body, maxEmbedResponse))
		_ = resp.Body.Close()
		cancel()
		status = resp.StatusCode
		if rerr != nil {
			lastErr = rerr
			continue
		}
		if resp.StatusCode == http.StatusOK {
			return data, status, nil
		}
		lastErr = fmt.Errorf("local LLM %s: %s", path, resp.Status)
		if !retryableStatus(resp.StatusCode) {
			return nil, status, lastErr
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("local LLM %s: request failed", path)
	}
	return nil, status, lastErr
}

// retryableStatus reports whether an HTTP status is worth a bounded retry:
// a rate limit or a server-side error. A 4xx like 400 (bad model) is not.
func retryableStatus(code int) bool {
	return code == http.StatusTooManyRequests || code >= 500
}

type generateResponse struct {
	Response string `json:"response"`
	Done     bool   `json:"done"`
	Error    string `json:"error"`
}

// OCR extracts text from a base64-encoded image using a vision model.
func (c *LLMClient) OCR(ctx context.Context, model, imageBase64 string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"model":  model,
		"prompt": "Extract all text from this image verbatim. Return only the text.",
		"images": []string{imageBase64},
		"stream": false,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("local LLM generate: %s", resp.Status)
	}
	var res generateResponse
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", err
	}
	if res.Error != "" {
		return "", fmt.Errorf("local LLM: %s", res.Error)
	}
	return res.Response, nil
}

// GenerateStream streams a completion, calling onDelta for each text fragment.
func (c *LLMClient) GenerateStream(ctx context.Context, model, prompt string, onDelta func(string) error) error {
	body, _ := json.Marshal(map[string]any{"model": model, "prompt": prompt, "stream": true})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("local LLM generate: %s", resp.Status)
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var chunk generateResponse
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			continue
		}
		if chunk.Error != "" {
			return fmt.Errorf("local LLM: %s", chunk.Error)
		}
		if chunk.Response != "" {
			if err := onDelta(chunk.Response); err != nil {
				return err
			}
		}
		if chunk.Done {
			break
		}
	}
	return scanner.Err()
}

type tagsResponse struct {
	Models []struct {
		Name string `json:"name"`
	} `json:"models"`
}

// Tags lists installed model names.
func (c *LLMClient) Tags(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("local LLM tags: %s", resp.Status)
	}
	var res tagsResponse
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(res.Models))
	for _, m := range res.Models {
		names = append(names, m.Name)
	}
	return names, nil
}

func (c *LLMClient) do(req *http.Request) (*http.Response, error) {
	if c.HTTPClient != nil {
		return c.HTTPClient.Do(req)
	}
	return http.DefaultClient.Do(req)
}
