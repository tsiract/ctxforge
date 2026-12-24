package rag

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// CloudOCRConfig points at an opt-in paid/cloud vision OCR provider. It speaks
// the OpenAI-compatible chat-completions protocol, which most hosted vision
// providers (OpenAI, Azure OpenAI, OpenRouter, …) implement, so the user can
// point ctxforge at whichever service they already pay for. The image is sent
// to that provider only when the user explicitly selects this engine.
type CloudOCRConfig struct {
	BaseURL string // API base, e.g. https://api.openai.com/v1
	APIKey  string
	Model   string // e.g. gpt-4o-mini
}

// Configured reports whether the cloud OCR provider has everything it needs.
func (c CloudOCRConfig) Configured() bool {
	return strings.TrimSpace(c.BaseURL) != "" && strings.TrimSpace(c.APIKey) != "" && strings.TrimSpace(c.Model) != ""
}

// OCRCloud extracts text from a base64-encoded image using a cloud vision
// model. Unlike the local engines it sends the image to the configured
// provider — that is the whole point of choosing it.
func OCRCloud(ctx context.Context, cfg CloudOCRConfig, b64 string) (string, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return "", fmt.Errorf("cloud OCR needs a provider URL")
	}
	if strings.TrimSpace(cfg.APIKey) == "" {
		return "", fmt.Errorf("cloud OCR needs an API key")
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return "", fmt.Errorf("cloud OCR needs a model")
	}
	body, _ := json.Marshal(map[string]any{
		"model": cfg.Model,
		"messages": []map[string]any{{
			"role": "user",
			"content": []map[string]any{
				{"type": "text", "text": "Extract all text from this image verbatim. Return only the text."},
				{"type": "image_url", "image_url": map[string]any{"url": imageDataURL(b64)}},
			},
		}},
		"stream": false,
	})
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	url := strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("cloud OCR %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", err
	}
	if out.Error != nil && out.Error.Message != "" {
		return "", fmt.Errorf("cloud OCR: %s", out.Error.Message)
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("cloud OCR: empty response")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

// imageDataURL wraps base64 image bytes in a data: URL, sniffing the media
// type from the raw bytes so the provider is not told the wrong format.
func imageDataURL(b64 string) string {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return "data:image/png;base64," + strings.TrimSpace(b64)
	}
	ct := http.DetectContentType(raw)
	if !strings.HasPrefix(ct, "image/") {
		ct = "image/png"
	}
	return "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(raw)
}
