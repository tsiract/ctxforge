package rag

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Embedding providers. An empty value means the built-in local Ollama path, so
// an existing installation keeps working without any configuration.
const (
	// ProviderOllama is a local Ollama-compatible HTTP API (the default).
	ProviderOllama = "ollama"
	// ProviderGemini is Google's Gemini embeddings API. It has a free daily
	// tier but publishes no usage API, so its daily usage is tracked locally.
	ProviderGemini = "gemini"
	// ProviderCloudflare is Cloudflare Workers AI (Models) embeddings. It is
	// the only provider here whose daily usage is queryable server-side, via the
	// Cloudflare GraphQL Analytics API.
	ProviderCloudflare = "cloudflare"
	// ProviderJina is the Jina AI embeddings API.
	ProviderJina = "jina"
	// ProviderOpenAI is any OpenAI-compatible /v1/embeddings endpoint. It covers
	// the many free-tier hosts that speak that shape (Mistral, Voyage, Together,
	// NVIDIA NIM, DeepInfra, …) without a bespoke adapter each; set the base URL
	// and model to point it anywhere.
	ProviderOpenAI = "openai"
)

// Per-provider defaults. The default endpoint and model are used when the
// configuration omits them, so selecting a provider is enough to get a working
// embedding backend. The model is the recommended "best" default for that
// provider and can be overridden per provider in ctxforge.config.json.
const (
	ollamaDefaultModel = "nomic-embed-text"
	ollamaDefaultURL   = "http://localhost:11434"

	geminiDefaultURL   = "https://generativelanguage.googleapis.com"
	geminiDefaultModel = "text-embedding-004"

	cloudflareDefaultURL   = "https://api.cloudflare.com/client/v4"
	cloudflareDefaultModel = "@cf/baai/bge-base-en-v1.5"

	jinaDefaultURL   = "https://api.jina.ai"
	jinaDefaultModel = "jina-embeddings-v3"

	openaiDefaultURL   = "https://api.openai.com"
	openaiDefaultModel = "text-embedding-3-small"
)

// KnownProviders lists the embedding providers this build understands, in the
// order they are documented.
func KnownProviders() []string {
	return []string{ProviderOllama, ProviderCloudflare, ProviderGemini, ProviderJina, ProviderOpenAI}
}

// DefaultModel returns the recommended model for a provider, so callers (and the
// config defaults) agree on one "best" choice per provider.
func DefaultModel(provider string) string { return defaultEmbedModel(provider) }

// DefaultURL returns the default endpoint for a provider.
func DefaultURL(provider string) string { return defaultEmbedURL(provider) }

// ProviderUsesUsageAPI reports whether the provider's daily usage can be read
// back from the provider itself. Only Cloudflare Workers AI exposes a usage
// API; every other provider is measured with the local ledger instead.
func ProviderUsesUsageAPI(provider string) bool { return provider == ProviderCloudflare }

// EmbedConfig selects the embedding backend, its credentials and its model. It
// is the single seam every provider plugs into: the pipeline depends on the
// embedder interface, and this picks which implementation to build.
//
// APIKey and AccountID are secrets and machine-specific, so they are never read
// from ctxforge.config.json — the CLI and server fill them from the environment
// (and ctxforge.env, already loaded).
type EmbedConfig struct {
	Provider  string // ollama (default) | gemini | cloudflare | jina
	Model     string // provider model id; empty falls back to the provider default
	BaseURL   string // endpoint override; empty falls back to the provider default
	APIKey    string // API key for the cloud providers
	AccountID string // Cloudflare account id (cloudflare only)
}

// Normalize resolves the provider, model and endpoint defaults so the rest of
// the code sees one concrete selection. An empty provider becomes Ollama. An
// unknown provider is left untouched so Validate can reject it explicitly
// instead of it silently degrading to a different backend.
func (c EmbedConfig) Normalize() EmbedConfig {
	c.Provider = strings.ToLower(strings.TrimSpace(c.Provider))
	if c.Provider == "" {
		c.Provider = ProviderOllama
	}
	if strings.TrimSpace(c.Model) == "" {
		c.Model = defaultEmbedModel(c.Provider)
	}
	if strings.TrimSpace(c.BaseURL) == "" {
		c.BaseURL = defaultEmbedURL(c.Provider)
	}
	c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	return c
}

// Validate reports whether the provider is one this build knows.
func (c EmbedConfig) Validate() error {
	for _, p := range KnownProviders() {
		if c.Provider == p {
			return nil
		}
	}
	return fmt.Errorf("unknown embedding provider %q (want %s)", c.Provider, strings.Join(KnownProviders(), ", "))
}

// IsCloud reports whether the selection is a hosted provider rather than the
// local Ollama API.
func (c EmbedConfig) IsCloud() bool {
	return c.Provider != "" && c.Provider != ProviderOllama
}

func defaultEmbedModel(provider string) string {
	switch provider {
	case ProviderGemini:
		return geminiDefaultModel
	case ProviderCloudflare:
		return cloudflareDefaultModel
	case ProviderJina:
		return jinaDefaultModel
	case ProviderOpenAI:
		return openaiDefaultModel
	default:
		return ollamaDefaultModel
	}
}

func defaultEmbedURL(provider string) string {
	switch provider {
	case ProviderGemini:
		return geminiDefaultURL
	case ProviderCloudflare:
		return cloudflareDefaultURL
	case ProviderJina:
		return jinaDefaultURL
	case ProviderOpenAI:
		return openaiDefaultURL
	default:
		return ollamaDefaultURL
	}
}

// embedder turns text into vectors. Every provider implements it, so the
// pipeline depends on the interface rather than on any one backend's API. The
// model is passed per call so a caller can override the configured default
// (e.g. the `--model` flag) without rebuilding the client.
type embedder interface {
	Embed(ctx context.Context, model, text string) ([]float32, error)
	EmbedBatch(ctx context.Context, model string, inputs []string) ([][]float32, error)
}

// newEmbedder builds the embedder for one provider selection. It is the single
// factory the direct path and the router both use.
func newEmbedder(cfg EmbedConfig) embedder {
	httpClient := &http.Client{Timeout: 0}
	switch cfg.Provider {
	case ProviderGemini:
		return &geminiEmbedder{baseURL: cfg.BaseURL, apiKey: cfg.APIKey, http: httpClient}
	case ProviderCloudflare:
		return &cloudflareEmbedder{baseURL: cfg.BaseURL, accountID: cfg.AccountID, apiKey: cfg.APIKey, http: httpClient}
	case ProviderJina, ProviderOpenAI:
		return &openAIEmbedder{baseURL: cfg.BaseURL, apiKey: cfg.APIKey, http: httpClient, provider: cfg.Provider}
	default:
		return &ollamaEmbedder{baseURL: cfg.BaseURL, http: httpClient}
	}
}

// NewLLMClientEmbed builds a client whose embedding calls go to the selected
// provider. The chat/OCR/tags endpoints stay Ollama-only; only embeddings are
// delegated, because that is the one step that benefits from a hosted model.
func NewLLMClientEmbed(cfg EmbedConfig) *LLMClient {
	cfg = cfg.Normalize()
	return NewLLMClientWith(cfg.BaseURL, newEmbedder(cfg))
}

// NewLLMClientWith builds a client from a base URL — used for the Ollama-only
// chat, vision-OCR and model-listing endpoints — and an explicit embedder. The
// router uses it to plug a multi-provider embedder into the same client.
func NewLLMClientWith(baseURL string, e embedder) *LLMClient {
	if baseURL == "" {
		baseURL = ollamaDefaultURL
	}
	return &LLMClient{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: &http.Client{Timeout: 0},
		embed:      e,
	}
}

// geminiEmbedder calls Google's Gemini embeddings API. A single embed is served
// through the batch endpoint so both paths share one shape.
//
//	batchEmbedContents: POST {base}/v1beta/models/{model}:batchEmbedContents
//	  header x-goog-api-key: {key}
//	  body {"requests":[{"model":"models/{model}","content":{"parts":[{"text":"..."}]}}]}
//	  reply {"embeddings":[{"values":[...]}]}
type geminiEmbedder struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

func (g *geminiEmbedder) Embed(ctx context.Context, model, text string) ([]float32, error) {
	vecs, err := g.embedMany(ctx, model, []string{text})
	if err != nil {
		return nil, err
	}
	return vecs[0], nil
}

func (g *geminiEmbedder) EmbedBatch(ctx context.Context, model string, inputs []string) ([][]float32, error) {
	return g.embedMany(ctx, model, inputs)
}

func (g *geminiEmbedder) embedMany(ctx context.Context, model string, inputs []string) ([][]float32, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	if strings.TrimSpace(g.apiKey) == "" {
		return nil, fmt.Errorf("gemini embed: missing API key (set CTXFORGE_EMBED_API_KEY or GEMINI_API_KEY)")
	}
	model = strings.TrimPrefix(strings.TrimSpace(model), "models/")
	url := fmt.Sprintf("%s/v1beta/models/%s:batchEmbedContents", g.baseURL, model)
	requests := make([]map[string]any, len(inputs))
	for i, in := range inputs {
		requests[i] = map[string]any{
			"model":   "models/" + model,
			"content": map[string]any{"parts": []map[string]any{{"text": in}}},
		}
	}
	data, _, err := postJSONURL(ctx, g.http, url, map[string]string{"x-goog-api-key": g.apiKey},
		map[string]any{"requests": requests}, embedTimeout, "gemini embed")
	if err != nil {
		return nil, err
	}
	var res struct {
		Embeddings []struct {
			Values []float32 `json:"values"`
		} `json:"embeddings"`
	}
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, err
	}
	if len(res.Embeddings) != len(inputs) {
		return nil, fmt.Errorf("gemini embed: returned %d vectors for %d inputs", len(res.Embeddings), len(inputs))
	}
	out := make([][]float32, len(res.Embeddings))
	for i, e := range res.Embeddings {
		out[i] = e.Values
	}
	return out, nil
}

// cloudflareEmbedder calls Cloudflare Workers AI. The account id is part of the
// path, and the model id (e.g. @cf/baai/bge-base-en-v1.5) is appended verbatim.
//
//	POST {base}/accounts/{account}/ai/run/{model}
//	  header Authorization: Bearer {token}
//	  body {"text":["...","..."]}
//	  reply {"result":{"shape":[n,dim],"data":[[...]]},"success":true,...}
type cloudflareEmbedder struct {
	baseURL   string
	accountID string
	apiKey    string
	http      *http.Client
}

func (c *cloudflareEmbedder) Embed(ctx context.Context, model, text string) ([]float32, error) {
	vecs, err := c.embedMany(ctx, model, []string{text})
	if err != nil {
		return nil, err
	}
	return vecs[0], nil
}

func (c *cloudflareEmbedder) EmbedBatch(ctx context.Context, model string, inputs []string) ([][]float32, error) {
	return c.embedMany(ctx, model, inputs)
}

func (c *cloudflareEmbedder) embedMany(ctx context.Context, model string, inputs []string) ([][]float32, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	if strings.TrimSpace(c.accountID) == "" {
		return nil, fmt.Errorf("cloudflare embed: missing account id (set CTXFORGE_CF_ACCOUNT_ID)")
	}
	if strings.TrimSpace(c.apiKey) == "" {
		return nil, fmt.Errorf("cloudflare embed: missing API token (set CTXFORGE_EMBED_API_KEY or CLOUDFLARE_API_TOKEN)")
	}
	url := fmt.Sprintf("%s/accounts/%s/ai/run/%s", c.baseURL, c.accountID, model)
	data, _, err := postJSONURL(ctx, c.http, url, map[string]string{"Authorization": "Bearer " + c.apiKey},
		map[string]any{"text": inputs}, embedTimeout, "cloudflare embed")
	if err != nil {
		return nil, err
	}
	var res struct {
		Result struct {
			Data [][]float32 `json:"data"`
		} `json:"result"`
		Success bool `json:"success"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
		// Some gateways return the model output without the {result:...} envelope.
		Data [][]float32 `json:"data"`
	}
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, err
	}
	vecs := res.Result.Data
	if len(vecs) == 0 {
		vecs = res.Data
	}
	if len(vecs) == 0 {
		if len(res.Errors) > 0 && res.Errors[0].Message != "" {
			return nil, fmt.Errorf("cloudflare embed: %s", res.Errors[0].Message)
		}
		return nil, fmt.Errorf("cloudflare embed: empty response")
	}
	if len(vecs) != len(inputs) {
		return nil, fmt.Errorf("cloudflare embed: returned %d vectors for %d inputs", len(vecs), len(inputs))
	}
	return vecs, nil
}

// openAIEmbedder calls an OpenAI-compatible embeddings endpoint. Both the Jina
// AI API and the generic ProviderOpenAI selection use it, because they share the
// same request and reply shape.
//
//	POST {base}/v1/embeddings
//	  header Authorization: Bearer {key}
//	  body {"model":"...","input":["...","..."]}
//	  reply {"data":[{"index":0,"embedding":[...]}, ...]}
type openAIEmbedder struct {
	baseURL  string
	apiKey   string
	http     *http.Client
	provider string // provider id, used only to label errors
}

func (o *openAIEmbedder) Embed(ctx context.Context, model, text string) ([]float32, error) {
	vecs, err := o.embedMany(ctx, model, []string{text})
	if err != nil {
		return nil, err
	}
	return vecs[0], nil
}

func (o *openAIEmbedder) EmbedBatch(ctx context.Context, model string, inputs []string) ([][]float32, error) {
	return o.embedMany(ctx, model, inputs)
}

func (o *openAIEmbedder) embedMany(ctx context.Context, model string, inputs []string) ([][]float32, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	name := orDefault(o.provider, "openai")
	if strings.TrimSpace(o.apiKey) == "" {
		return nil, fmt.Errorf("%s embed: missing API key (set CTXFORGE_EMBED_API_KEY)", name)
	}
	url := o.baseURL + "/v1/embeddings"
	// task stays unset so indexing and querying share one embedding space;
	// setting asymmetric tasks here would require distinguishing the two calls.
	data, _, err := postJSONURL(ctx, o.http, url, map[string]string{"Authorization": "Bearer " + o.apiKey},
		map[string]any{"model": model, "input": inputs}, embedTimeout, name+" embed")
	if err != nil {
		return nil, err
	}
	var res struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, err
	}
	if len(res.Data) != len(inputs) {
		return nil, fmt.Errorf("%s embed: returned %d vectors for %d inputs", name, len(res.Data), len(inputs))
	}
	out := make([][]float32, len(res.Data))
	for _, d := range res.Data {
		if d.Index >= 0 && d.Index < len(out) {
			out[d.Index] = d.Embedding
		}
	}
	return out, nil
}

// postJSONURL POSTs a JSON body to an absolute URL with extra headers and
// returns the body and the last HTTP status. It retries a transient failure (a
// transport error, 429, or 5xx) with bounded backoff and stops immediately on a
// non-retryable status. label prefixes every error so a failure names the
// provider that produced it.
func postJSONURL(ctx context.Context, httpClient *http.Client, url string, headers map[string]string, payload any, timeout time.Duration, label string) ([]byte, int, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	client := httpClient
	if client == nil {
		client = http.DefaultClient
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
		req, rerr := http.NewRequestWithContext(reqCtx, http.MethodPost, url, strings.NewReader(string(body)))
		if rerr != nil {
			cancel()
			return nil, 0, rerr
		}
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, derr := client.Do(req)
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
		lastErr = fmt.Errorf("%s: %s", label, resp.Status)
		if !retryableStatus(resp.StatusCode) {
			return nil, status, lastErr
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("%s: request failed", label)
	}
	return nil, status, lastErr
}
