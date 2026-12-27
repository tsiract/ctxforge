package rag

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// LLMClient is a client for an embedding backend plus the local Ollama HTTP
// API. Embedding calls are delegated to the configured provider (see
// EmbedConfig in embed.go); the chat, vision-OCR and model-listing endpoints
// remain Ollama-only, because a hosted embedding provider does not serve them.
type LLMClient struct {
	BaseURL    string
	HTTPClient *http.Client
	// embed is the configured embedding backend. When nil the built-in Ollama
	// backend using BaseURL is used, which keeps NewLLMClient and direct
	// construction backward compatible.
	embed embedder
}

// NewLLMClient builds a client for a local Ollama-compatible server. The shared
// HTTP client carries no global timeout so a long streamed generation is not
// cut off; the embedding calls apply their own per-request deadline instead.
func NewLLMClient(baseURL string) *LLMClient {
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	return &LLMClient{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: &http.Client{Timeout: 0},
	}
}

// backend returns the embedder to use: the configured provider, or the built-in
// Ollama backend when none was configured.
func (c *LLMClient) backend() embedder {
	if c.embed != nil {
		return c.embed
	}
	return &ollamaEmbedder{baseURL: c.BaseURL, http: c.HTTPClient}
}

type embeddingResponse struct {
	Embedding []float32 `json:"embedding"`
}

type embedBatchResponse struct {
	Embeddings [][]float32 `json:"embeddings"`
	Error      string      `json:"error"`
}

// Embed returns the embedding vector for a prompt, using the given model, via
// the configured provider. A transient failure is retried with bounded
// backoff; each attempt has an explicit timeout.
func (c *LLMClient) Embed(ctx context.Context, model, prompt string) ([]float32, error) {
	return c.backend().Embed(ctx, model, prompt)
}

// EmbedBatch embeds several inputs in one request through the configured
// provider. The local Ollama path returns errEmbedBatchUnsupported when the
// server lacks the batch endpoint so the caller can fall back to Embed; the
// cloud providers always batch natively. The number of returned vectors always
// equals the number of inputs.
func (c *LLMClient) EmbedBatch(ctx context.Context, model string, inputs []string) ([][]float32, error) {
	return c.backend().EmbedBatch(ctx, model, inputs)
}

// ollamaEmbedder talks to a local Ollama-compatible HTTP API through
// /api/embeddings and /api/embed.
type ollamaEmbedder struct {
	baseURL string
	http    *http.Client
}

func (o *ollamaEmbedder) Embed(ctx context.Context, model, prompt string) ([]float32, error) {
	data, _, err := postJSONURL(ctx, o.http, o.baseURL+"/api/embeddings", nil,
		map[string]any{"model": model, "prompt": prompt}, embedTimeout, "local LLM /api/embeddings")
	if err != nil {
		return nil, err
	}
	var res embeddingResponse
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, err
	}
	return res.Embedding, nil
}

func (o *ollamaEmbedder) EmbedBatch(ctx context.Context, model string, inputs []string) ([][]float32, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	data, status, err := postJSONURL(ctx, o.http, o.baseURL+"/api/embed", nil,
		map[string]any{"model": model, "input": inputs}, embedTimeout, "local LLM /api/embed")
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
