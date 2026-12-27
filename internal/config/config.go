// Package config loads the optional, gitignored configuration that the Go
// server and the Svelte dev tooling share, so the port and host literals live in
// one place instead of being repeated in Go, Vite, Playwright, the Makefile and
// the docs.
//
// Two files are read from a project root and both are optional. They are named
// with a ctxforge. prefix so they never collide with a project's own config.json
// or .env:
//
//   - ctxforge.config.json — non-secret settings shared by every process. When
//     it is absent the built-in defaults are used, so a clean checkout and CI
//     behave exactly as before.
//   - ctxforge.env — secrets and overrides for the services the user configures
//     (tracker tokens, the local LLM URL). Real environment variables always win
//     over the file.
//
// `ctxforge init` writes both from the bundled templates (Scaffold) so a project
// starts with a ready-to-edit configuration; Load and LoadEnvFile read them.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tsiract/ctxforge/internal/rag"
	"github.com/tsiract/ctxforge/internal/retrieval"
)

const (
	// FileName is the shared configuration file at a project root.
	FileName = "ctxforge.config.json"
	// EnvFileName is the optional dotenv file at a project root.
	EnvFileName = "ctxforge.env"
)

// Config is the shared, non-secret runtime configuration. It is intentionally
// small: only the values that the Go server and the Svelte dev tooling must
// agree on. Secrets never belong here; they live in ctxforge.env.
type Config struct {
	Host      string    `json:"host"`
	Port      int       `json:"port"`
	WebPort   int       `json:"webPort"`
	E2EPort   int       `json:"e2ePort"`
	Qdrant    Qdrant    `json:"qdrant"`
	Retrieval Retrieval `json:"retrieval"`
	Embedding Embedding `json:"embedding"`
}

// Embedding selects the embedding backend and how a chain of them is used. It
// holds only the non-secret part of the selection: the provider(s), the model(s)
// and the strategy. Selecting a hosted provider means the embeddings leave the
// machine, so the API key — a secret — is read from the environment (and
// ctxforge.env) rather than from this file. An empty provider keeps the built-in
// local Ollama path, so a clean checkout and CI behave exactly as before.
type Embedding struct {
	// Provider is the primary backend: one of ollama (the default), cloudflare,
	// gemini, jina or openai (any OpenAI-compatible endpoint).
	Provider string `json:"provider"`
	// Model overrides the primary provider's model. Empty uses Models[provider],
	// or the provider's built-in "best" default.
	Model string `json:"model"`
	// Fallback lists further providers, in priority order, to use when the
	// primary fails or exhausts its daily budget. Every provider in the chain
	// must produce the same embedding model and dimension, because they share
	// one vector collection.
	Fallback []string `json:"fallback"`
	// Models overrides the recommended model per provider (the "best model" to
	// use). An omitted provider keeps its built-in default.
	Models map[string]string `json:"models"`
	// Strategy selects how a chain of providers is used: "first" (the default)
	// always uses the primary and only moves on when it fails or is over budget;
	// "round-robin" rotates the starting provider across calls.
	Strategy string `json:"strategy"`
	// DailyLimit caps requests per provider per UTC day so the router can steer
	// around an exhausted free tier. An omitted or zero entry means no local cap.
	DailyLimit map[string]int `json:"dailyLimit"`
}

// Retrieval carries the hybrid-retrieval knobs (candidate limits, fusion
// weights, context budget). It mirrors retrieval.Config so the same values can
// be tuned from ctxforge.config.json without a rebuild.
type Retrieval struct {
	TopK           int     `json:"topK"`
	DenseLimit     int     `json:"denseLimit"`
	LexicalLimit   int     `json:"lexicalLimit"`
	DenseWeight    float64 `json:"denseWeight"`
	LexicalWeight  float64 `json:"lexicalWeight"`
	RRFK           float64 `json:"rrfK"`
	Expand         bool    `json:"expand"`
	NeighborRadius int     `json:"neighborRadius"`
	ContextBudget  int     `json:"contextBudget"`
}

// UnmarshalJSON decodes a "retrieval" block over the values already present in
// the receiver, so an omitted field keeps its default instead of collapsing to
// the Go zero value. That matters most for "expand", which defaults to true but
// must be turned off by an explicit false. Load fills the receiver from
// Defaults first, so absence and an explicit value behave differently.
func (r *Retrieval) UnmarshalJSON(data []byte) error {
	var wire struct {
		TopK           *int     `json:"topK"`
		DenseLimit     *int     `json:"denseLimit"`
		LexicalLimit   *int     `json:"lexicalLimit"`
		DenseWeight    *float64 `json:"denseWeight"`
		LexicalWeight  *float64 `json:"lexicalWeight"`
		RRFK           *float64 `json:"rrfK"`
		Expand         *bool    `json:"expand"`
		NeighborRadius *int     `json:"neighborRadius"`
		ContextBudget  *int     `json:"contextBudget"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	if wire.TopK != nil {
		r.TopK = *wire.TopK
	}
	if wire.DenseLimit != nil {
		r.DenseLimit = *wire.DenseLimit
	}
	if wire.LexicalLimit != nil {
		r.LexicalLimit = *wire.LexicalLimit
	}
	if wire.DenseWeight != nil {
		r.DenseWeight = *wire.DenseWeight
	}
	if wire.LexicalWeight != nil {
		r.LexicalWeight = *wire.LexicalWeight
	}
	if wire.RRFK != nil {
		r.RRFK = *wire.RRFK
	}
	if wire.Expand != nil {
		r.Expand = *wire.Expand
	}
	if wire.NeighborRadius != nil {
		r.NeighborRadius = *wire.NeighborRadius
	}
	if wire.ContextBudget != nil {
		r.ContextBudget = *wire.ContextBudget
	}
	return nil
}

// Pipeline converts the config section to the retrieval package's config,
// applying its defaults for any zero field.
func (r Retrieval) Pipeline() retrieval.Config {
	c := retrieval.DefaultConfig()
	if r.TopK > 0 {
		c.TopK = r.TopK
	}
	if r.DenseLimit > 0 {
		c.DenseLimit = r.DenseLimit
	}
	if r.LexicalLimit > 0 {
		c.LexicalLimit = r.LexicalLimit
	}
	if r.DenseWeight > 0 {
		c.DenseWeight = r.DenseWeight
	}
	if r.LexicalWeight > 0 {
		c.LexicalWeight = r.LexicalWeight
	}
	if r.RRFK > 0 {
		c.RRFK = r.RRFK
	}
	c.Expand = r.Expand
	if r.NeighborRadius > 0 {
		c.NeighborRadius = r.NeighborRadius
	}
	if r.ContextBudget > 0 {
		c.ContextBudget = r.ContextBudget
	}
	return c
}

// Qdrant is the local vector-database configuration. When Enabled is false the
// server keeps the built-in SQLite brute-force search, so a clean checkout and
// CI behave exactly as before. The API key never belongs here; it is a secret
// and lives in ctxforge.env as CTXFORGE_QDRANT_API_KEY.
type Qdrant struct {
	// Enabled turns on the Qdrant-backed vector index.
	Enabled bool `json:"enabled"`
	// Host and Port address the local Qdrant gRPC endpoint (default 6334).
	Host string `json:"host"`
	Port int    `json:"port"`
	// TLS enables a TLS gRPC connection.
	TLS bool `json:"tls"`
}

// Addr is the host:port a gRPC client dials.
func (q Qdrant) Addr() string {
	host := q.Host
	if strings.TrimSpace(host) == "" {
		host = Defaults().Qdrant.Host
	}
	port := q.Port
	if !validPort(port) {
		port = Defaults().Qdrant.Port
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

// Defaults are the values used when ctxforge.config.json is absent or omits a
// field.
func Defaults() Config {
	return Config{
		Host:    "127.0.0.1",
		Port:    7717,
		WebPort: 5173,
		E2EPort: 7718,
		Qdrant: Qdrant{
			Enabled: false,
			Host:    "127.0.0.1",
			Port:    6334,
		},
		Retrieval: Retrieval{
			TopK:           8,
			DenseLimit:     50,
			LexicalLimit:   50,
			DenseWeight:    1,
			LexicalWeight:  1,
			RRFK:           60,
			Expand:         true,
			NeighborRadius: 1,
			ContextBudget:  8000,
		},
		Embedding: Embedding{
			Provider: "ollama",
			Strategy: "first",
			Models:   recommendedModels(),
		},
	}
}

// recommendedModels is the "best model" default for each embedding provider, so
// the config carries one explicit choice per provider even before it is edited.
// It reads the providers' own defaults so the two never drift.
func recommendedModels() map[string]string {
	m := make(map[string]string, len(rag.KnownProviders()))
	for _, p := range rag.KnownProviders() {
		m[p] = rag.DefaultModel(p)
	}
	return m
}

// Load reads <root>/ctxforge.config.json over Defaults. A missing file is not
// an error; a malformed file is, so a typo fails loudly instead of silently
// reverting to the defaults. Present-but-invalid fields (an empty host, an
// out-of-range port) fall back to their default.
func Load(root string) (Config, error) {
	cfg := Defaults()
	data, err := os.ReadFile(filepath.Join(root, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Defaults(), fmt.Errorf("%s: %w", FileName, err)
	}
	return cfg.normalized(), nil
}

func (c Config) normalized() Config {
	d := Defaults()
	if strings.TrimSpace(c.Host) == "" {
		c.Host = d.Host
	}
	if !validPort(c.Port) {
		c.Port = d.Port
	}
	if !validPort(c.WebPort) {
		c.WebPort = d.WebPort
	}
	if !validPort(c.E2EPort) {
		c.E2EPort = d.E2EPort
	}
	if strings.TrimSpace(c.Qdrant.Host) == "" {
		c.Qdrant.Host = d.Qdrant.Host
	}
	if !validPort(c.Qdrant.Port) {
		c.Qdrant.Port = d.Qdrant.Port
	}
	c.Embedding = c.Embedding.normalized()
	return c
}

// normalized folds the embedding selection into one canonical form: a known
// provider id, a known strategy and lower-cased fallback names, so the rest of
// the code compares plain strings.
func (e Embedding) normalized() Embedding {
	e.Provider = strings.ToLower(strings.TrimSpace(e.Provider))
	if e.Provider == "" {
		e.Provider = "ollama"
	}
	switch strings.ToLower(strings.TrimSpace(e.Strategy)) {
	case "round-robin", "roundrobin", "round_robin":
		e.Strategy = "round-robin"
	default:
		e.Strategy = "first"
	}
	fallback := make([]string, 0, len(e.Fallback))
	for _, f := range e.Fallback {
		if v := strings.ToLower(strings.TrimSpace(f)); v != "" {
			fallback = append(fallback, v)
		}
	}
	// Fold an empty slice/map to nil so a scaffolded file (which writes an empty
	// "fallback":[] / "dailyLimit":{}) loads back to exactly the defaults.
	if len(fallback) == 0 {
		e.Fallback = nil
	} else {
		e.Fallback = fallback
	}
	if len(e.DailyLimit) == 0 {
		e.DailyLimit = nil
	}
	return e
}

func validPort(p int) bool { return p >= 1 && p <= 65535 }

// BaseURL is the URL clients use to reach the HTTP server. A wildcard bind
// address is rewritten to loopback, which is what a local client can dial.
func (c Config) BaseURL() string {
	host := c.Host
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(c.Port))
}

// LoadEnvFile reads simple KEY=VALUE lines from <root>/ctxforge.env and sets
// each key that is not already present in the process environment. It is
// best-effort: a missing file is ignored and a malformed line is skipped, so it
// can never make a command fail. An environment variable that is already set (a
// real shell export, CI, or a test) always wins over the file.
func LoadEnvFile(root string) {
	data, err := os.ReadFile(filepath.Join(root, EnvFileName))
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := parseEnvLine(line)
		if !ok {
			continue
		}
		if _, present := os.LookupEnv(key); present {
			continue
		}
		_ = os.Setenv(key, value)
	}
}

func parseEnvLine(line string) (key, value string, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	line = strings.TrimPrefix(line, "export ")
	eq := strings.IndexByte(line, '=')
	if eq <= 0 {
		return "", "", false
	}
	key = strings.TrimSpace(line[:eq])
	if !validEnvKey(key) {
		return "", "", false
	}
	value = strings.TrimSpace(line[eq+1:])
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
			value = value[1 : len(value)-1]
		}
	}
	return key, value, true
}

func validEnvKey(key string) bool {
	if key == "" {
		return false
	}
	for i, r := range key {
		switch {
		case r == '_':
		case r >= 'A' && r <= 'Z':
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}
