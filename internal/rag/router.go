package rag

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/tsiract/ctxforge/internal/store"
)

// Provider-selection strategies for a chain of more than one provider.
const (
	// StrategyFirst always starts at the first provider and only moves on when
	// it fails or exhausts its daily budget ("the first provider firsts").
	StrategyFirst = "first"
	// StrategyRoundRobin rotates the starting provider across calls, spreading
	// load over the chain.
	StrategyRoundRobin = "round-robin"
)

// RouterConfig selects one embedding provider or an ordered chain of them.
//
// Every provider in a chain should produce the same embedding model and
// dimension: the vectors all land in one collection, so mixing different
// embedding spaces would break retrieval. A chain is therefore a way to share
// the load across interchangeable free tiers, not to combine unlike models.
type RouterConfig struct {
	Chain []EmbedConfig
	// Strategy is StrategyFirst (the default when blank) or StrategyRoundRobin.
	Strategy string
	// Store, when set, records every call in the daily usage ledger and is read
	// for per-provider budget gating. A nil Store disables both.
	Store *store.Store
	// DailyLimit caps how many requests a provider may serve per UTC day before
	// the router prefers the next candidate. A missing or zero entry means "no
	// local cap". This only steers the router; a provider-side quota is still
	// enforced by the provider.
	DailyLimit map[string]int
}

// routerEmbedder dispatches embedding calls across an ordered chain of
// providers according to the strategy, records each call in the usage ledger,
// and skips a provider that has hit its configured daily cap or failed.
type routerEmbedder struct {
	chain    []EmbedConfig
	impls    []embedder
	strategy string
	store    *store.Store
	limits   map[string]int

	// localURL, when set, returns the live base URL of the local Ollama
	// endpoint. An Ollama chain entry follows it, so changing the LLM URL at
	// runtime (the settings API, or a test stub) steers embeddings too.
	localURL func() string

	rr int // round-robin cursor (guarded by mu)

	mu   sync.Mutex
	day  string
	used map[string]int // provider -> requests served today (in-memory mirror)
}

// newRouterEmbedder validates the chain and builds one embedder per provider.
func newRouterEmbedder(rc RouterConfig) (*routerEmbedder, error) {
	chain := rc.Chain
	if len(chain) == 0 {
		chain = []EmbedConfig{{Provider: ProviderOllama}}
	}
	impls := make([]embedder, len(chain))
	seen := map[string]bool{}
	normalized := make([]EmbedConfig, len(chain))
	for i, c := range chain {
		c = c.Normalize()
		if err := c.Validate(); err != nil {
			return nil, err
		}
		if seen[c.Provider] {
			return nil, fmt.Errorf("embedding provider %q appears twice in the chain", c.Provider)
		}
		seen[c.Provider] = true
		normalized[i] = c
		impls[i] = newEmbedder(c)
	}
	strategy := strings.ToLower(strings.TrimSpace(rc.Strategy))
	if strategy != StrategyRoundRobin {
		strategy = StrategyFirst
	}
	r := &routerEmbedder{
		chain:    normalized,
		impls:    impls,
		strategy: strategy,
		store:    rc.Store,
		limits:   rc.DailyLimit,
		day:      utcToday(),
		used:     map[string]int{},
	}
	r.seedUsage()
	return r, nil
}

// seedUsage loads today's request counts from the ledger so a fresh process
// continues an existing day's budget instead of resetting it.
func (r *routerEmbedder) seedUsage() {
	if r.store == nil {
		return
	}
	rows, err := r.store.UsageOn(r.day)
	if err != nil {
		return
	}
	for _, row := range rows {
		r.used[row.Provider] += row.Requests
	}
}

// rollDay resets the in-memory mirror when the UTC day changes mid-process.
func (r *routerEmbedder) rollDay() {
	today := utcToday()
	if today == r.day {
		return
	}
	r.day = today
	r.used = map[string]int{}
	r.seedUsage()
}

// order returns the provider indices to try, starting from the strategy's
// preferred provider.
func (r *routerEmbedder) order() []int {
	n := len(r.chain)
	start := 0
	if r.strategy == StrategyRoundRobin {
		r.mu.Lock()
		start = r.rr % n
		r.rr++
		r.mu.Unlock()
	}
	out := make([]int, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, (start+i)%n)
	}
	return out
}

// withinBudget reports whether a provider may serve another request today.
//
// The cap fires at QuotaThreshold (95%) of the configured daily limit, not at
// 100%, so a chain rotates away from a nearly-spent provider before it runs dry
// and the run stops short of the provider's own hard quota.
func (r *routerEmbedder) withinBudget(idx int) bool {
	lim := r.limits[r.chain[idx].Provider]
	if lim <= 0 {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return float64(r.used[r.chain[idx].Provider]) < float64(lim)*QuotaThreshold
}

// modelFor picks the model for one provider: a caller-supplied hint when there
// is only one provider (so `--model` still works), otherwise the provider's
// configured model.
func (r *routerEmbedder) modelFor(idx int, hint string) string {
	hint = strings.TrimSpace(hint)
	if len(r.chain) == 1 && hint != "" {
		return hint
	}
	if m := strings.TrimSpace(r.chain[idx].Model); m != "" {
		return m
	}
	return defaultEmbedModel(r.chain[idx].Provider)
}

// backend returns the embedder for one chain entry. A local Ollama entry
// follows the live LLM base URL when one is wired, so a runtime endpoint change
// is reflected without rebuilding the chain.
func (r *routerEmbedder) backend(idx int) embedder {
	if r.localURL == nil {
		return r.impls[idx]
	}
	if p := strings.ToLower(strings.TrimSpace(r.chain[idx].Provider)); p != "" && p != ProviderOllama {
		return r.impls[idx]
	}
	url := strings.TrimRight(strings.TrimSpace(r.localURL()), "/")
	r.mu.Lock()
	defer r.mu.Unlock()
	if url == "" || url == r.chain[idx].BaseURL {
		return r.impls[idx]
	}
	httpClient := &http.Client{Timeout: 0}
	if old, ok := r.impls[idx].(*ollamaEmbedder); ok && old.http != nil {
		httpClient = old.http
	}
	r.chain[idx].BaseURL = url
	r.impls[idx] = &ollamaEmbedder{baseURL: url, http: httpClient}
	return r.impls[idx]
}

func (r *routerEmbedder) Embed(ctx context.Context, model, text string) ([]float32, error) {
	var lastErr error
	r.rollDay()
	for _, idx := range r.order() {
		if !r.withinBudget(idx) {
			continue
		}
		m := r.modelFor(idx, model)
		v, err := r.backend(idx).Embed(ctx, m, text)
		if err != nil {
			lastErr = err
			continue
		}
		r.record(r.chain[idx], m, "embed", 1, len(text))
		return v, nil
	}
	return nil, r.exhausted(lastErr)
}

func (r *routerEmbedder) EmbedBatch(ctx context.Context, model string, inputs []string) ([][]float32, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	var lastErr error
	r.rollDay()
	chars := 0
	for _, in := range inputs {
		chars += len(in)
	}
	for _, idx := range r.order() {
		if !r.withinBudget(idx) {
			continue
		}
		m := r.modelFor(idx, model)
		vecs, err := r.backend(idx).EmbedBatch(ctx, m, inputs)
		if err != nil {
			lastErr = err
			continue
		}
		r.record(r.chain[idx], m, "embed_batch", len(inputs), chars)
		return vecs, nil
	}
	return nil, r.exhausted(lastErr)
}

// record writes one call to the ledger and bumps the in-memory budget mirror.
func (r *routerEmbedder) record(cfg EmbedConfig, model, kind string, inputs, chars int) {
	r.mu.Lock()
	r.used[cfg.Provider]++
	r.mu.Unlock()
	if r.store == nil {
		return
	}
	now := time.Now().UTC()
	_ = r.store.RecordUsage(store.UsageRow{
		Day:       now.Format("2006-01-02"),
		Provider:  cfg.Provider,
		Model:     model,
		Kind:      kind,
		Requests:  1,
		Inputs:    inputs,
		Chars:     chars,
		Tokens:    estimateTokens(chars),
		UpdatedAt: now.Format(time.RFC3339),
	})
}

// exhausted turns the collected errors into one message, naming the budget case
// when no provider was even attempted.
func (r *routerEmbedder) exhausted(lastErr error) error {
	if lastErr != nil {
		return lastErr
	}
	return fmt.Errorf("embedding halted: every provider in the chain has reached the %.0f%% daily guard; embedding stops until the allowance resets at 00:00 UTC", QuotaThreshold*100)
}

// utcToday is today's date in UTC, the boundary the providers' daily quotas and
// the usage ledger share.
func utcToday() string { return time.Now().UTC().Format("2006-01-02") }

// estimateTokens approximates a token count from a character count. It is a
// local, provider-agnostic estimate for the usage report, not a billed figure:
// roughly four characters per token for English prose.
func estimateTokens(chars int) int { return (chars + 3) / 4 }
