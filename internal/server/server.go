// Package server serves the whole Context Forge application from one handler
// tree: the local web UI and its human JSON API under /api, and the machine
// Context API under /v1.
//
// The two faces authenticate per path:
//
//   - /api and the SPA are the human UI. When the server binds to loopback only
//     they are open to the local machine; on any other address the browser must
//     first send a temporary PIN and receives a short-lived session cookie.
//   - /v1 is the machine Context API. It requires a bearer key when one is
//     configured; /v1/health is always public.
//
// `ctxforge serve` runs this server behind the embedded, prebuilt UI. During
// development `make dev` runs the same server and additionally starts Vite for
// live UI reload.
package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/tsiract/ctxforge/internal/mcpserver"
	"github.com/tsiract/ctxforge/internal/rag"
	"github.com/tsiract/ctxforge/internal/retrieval"
	"github.com/tsiract/ctxforge/internal/store"
	"github.com/tsiract/ctxforge/internal/vector"
	"github.com/tsiract/ctxforge/internal/webui"
)

const (
	sessionCookie = "ctxforge_session"
	sessionTTL    = 12 * time.Hour
)

// Config configures a server instance.
type Config struct {
	Root      string // project root scanned by extract
	Addr      string // host:port to bind
	PIN       string // required for the UI when Addr is not loopback
	APIKey    string // required for /v1 when Addr is not loopback
	LLMURL    string // initial local LLM URL when no setting is stored
	StorePath string // SQLite database path
	Version   string // ctxforge version, recorded by a UI-driven `setup`

	// Qdrant* configure the optional local vector index. When QdrantEnabled is
	// false (the default) retrieval uses the SQLite brute-force path, so a
	// clean checkout and CI behave exactly as before.
	QdrantEnabled bool
	QdrantHost    string
	QdrantPort    int
	QdrantTLS     bool
	QdrantAPIKey  string

	// Retrieval tunes the hybrid pipeline (candidate limits, fusion weights,
	// context budget). The zero value uses the package defaults.
	Retrieval retrieval.Config

	// EmbedChain / EmbedStrategy / EmbedDailyLimit select the embedding
	// provider chain, mirroring the "embedding" block of ctxforge.config.json.
	// An empty chain keeps the built-in local Ollama path.
	EmbedChain      []rag.EmbedConfig
	EmbedStrategy   string
	EmbedDailyLimit map[string]int
}

// Server holds the runtime state for both faces of the application.
type Server struct {
	root     string
	addr     string
	host     string
	local    bool
	pin      string
	apiKey   string
	version  string
	store    *store.Store
	pipeline *rag.Pipeline
	searcher *retrieval.Searcher
	vec      vector.Store
	mcp      *mcpserver.Server
	dist     fs.FS

	mu       sync.Mutex
	sessions map[string]time.Time

	analyzeMu sync.Mutex

	cancel context.CancelFunc
}

// New builds a server. It opens the SQLite store and prepares the embedded UI.
func New(cfg Config) (*Server, error) {
	dist, err := webui.FS()
	if err != nil {
		return nil, err
	}
	st, err := store.Open(cfg.StorePath)
	if err != nil {
		return nil, err
	}
	llmURL := cfg.LLMURL
	if llmURL == "" {
		// The `ollamaUrl` key is the historical name for the local LLM URL; an
		// older install keeps working because the setting is read from it too.
		if v, err := st.GetKV("ollamaUrl", ""); err == nil && v != "" {
			llmURL = v
		}
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		host = cfg.Addr
		port = ""
	}
	mcpHost := host
	if mcpHost == "" || mcpHost == "0.0.0.0" || mcpHost == "::" {
		mcpHost = "127.0.0.1"
	}
	mcpBase := "http://" + mcpHost
	if port != "" {
		mcpBase += ":" + port
	}
	// The vector index is optional. When enabled, the connection is lazy, so an
	// unreachable Qdrant does not stop startup; the searcher degrades to the
	// SQLite brute-force path and reports that it did.
	var vec vector.Store
	if cfg.QdrantEnabled {
		q, qerr := vector.NewQdrant(vector.QdrantConfig{
			Host:   cfg.QdrantHost,
			Port:   cfg.QdrantPort,
			APIKey: cfg.QdrantAPIKey,
			UseTLS: cfg.QdrantTLS,
		})
		if qerr != nil {
			return nil, fmt.Errorf("configure qdrant: %w", qerr)
		}
		vec = q
	}
	s := &Server{
		root:     cfg.Root,
		addr:     cfg.Addr,
		host:     host,
		local:    IsLoopback(host),
		pin:      cfg.PIN,
		apiKey:   cfg.APIKey,
		version:  cfg.Version,
		store:    st,
		vec:      vec,
		dist:     dist,
		sessions: map[string]time.Time{},
	}
	// Embeddings run through the configured provider chain, with the store as
	// the usage ledger. An empty chain resolves to local Ollama, so a default
	// install behaves exactly as before.
	pipeline, perr := rag.NewPipelineWithRouter(rag.RouterConfig{
		Chain:      cfg.EmbedChain,
		Strategy:   cfg.EmbedStrategy,
		Store:      st,
		DailyLimit: cfg.EmbedDailyLimit,
	}, llmURL)
	if perr != nil {
		_ = st.Close()
		return nil, fmt.Errorf("configure embedding: %w", perr)
	}
	s.pipeline = pipeline
	s.searcher = retrieval.NewSearcher(st, vec, cfg.Retrieval, s.embeddingModel)
	if vec != nil {
		// Prime the vector collection so the first query uses the dense index
		// instead of degrading to SQLite. Best-effort and bounded: an
		// unreachable Qdrant must not stall startup, and each query reports its
		// own degradation.
		pctx, pcancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = s.searcher.Ensure(pctx)
		pcancel()
	}
	s.mcp = mcpserver.NewWithStore(st, mcpserver.Config{
		LLMURL:          llmURL,
		APIBase:         mcpBase,
		Root:            cfg.Root,
		Searcher:        s.searcher,
		EmbedChain:      cfg.EmbedChain,
		EmbedStrategy:   cfg.EmbedStrategy,
		EmbedDailyLimit: cfg.EmbedDailyLimit,
	})
	// The process-ledger runner drains queued UI jobs (prompt submissions)
	// whose due time has elapsed; the rewrite scheduler drives the tickets a
	// user moved to Todo. Both share the server context.
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	go s.runJobs(ctx)
	go s.runRewriteScheduler(ctx)
	return s, nil
}

// Close releases resources and stops the deferred queue.
func (s *Server) Close() error {
	if s.cancel != nil {
		s.cancel()
	}
	if s.vec != nil {
		_ = s.vec.Close()
	}
	return s.store.Close()
}

// Local reports whether the server is bound to loopback only.
func (s *Server) Local() bool { return s.local }

// Handler builds the full HTTP handler tree.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Session endpoints are always reachable.
	mux.HandleFunc("GET /api/session", s.handleSessionGet)
	mux.HandleFunc("POST /api/session", s.handleSessionPost)
	mux.HandleFunc("POST /api/session/logout", s.handleLogout)

	// Protected API.
	mux.HandleFunc("GET /api/facts", s.protected(s.handleFacts))
	mux.HandleFunc("GET /api/settings", s.protected(s.handleSettingsGet))
	mux.HandleFunc("POST /api/settings", s.protected(s.handleSettingsPost))

	mux.HandleFunc("GET /api/setup", s.protected(s.handleSetupGet))
	mux.HandleFunc("POST /api/setup", s.protected(s.handleSetupPost))

	mux.HandleFunc("GET /api/knowledge/documents", s.protected(s.handleDocuments))
	mux.HandleFunc("POST /api/knowledge/text", s.protected(s.handleAddText))
	mux.HandleFunc("POST /api/knowledge/upload", s.protected(s.handleUpload))
	mux.HandleFunc("POST /api/knowledge/query", s.protected(s.handleQuery))
	mux.HandleFunc("DELETE /api/knowledge/documents/{id}", s.protected(s.handleDeleteDocument))

	mux.HandleFunc("GET /api/integrations", s.protected(s.handleIntegrationsGet))
	mux.HandleFunc("POST /api/integrations", s.protected(s.handleIntegrationsPost))
	mux.HandleFunc("POST /api/integrations/{kind}/verify", s.protected(s.handleIntegrationVerify))
	mux.HandleFunc("POST /api/integrations/{kind}/import", s.protected(s.handleIntegrationImport))

	// n8n: a catalog of marketplace integrations the user enables. ctxforge
	// records which node is enabled and its parameters; the workflow id and the
	// shared n8n base URL are managed for the user.
	mux.HandleFunc("GET /api/integrations/n8n", s.protected(s.handleN8nGet))
	mux.HandleFunc("POST /api/integrations/n8n", s.protected(s.handleN8nAdd))
	mux.HandleFunc("POST /api/integrations/n8n/{id}/toggle", s.protected(s.handleN8nToggle))
	mux.HandleFunc("DELETE /api/integrations/n8n/{id}", s.protected(s.handleN8nRemove))

	// Inventory: the third-party services a project depends on, recorded as a
	// project file beside the n8n registry.
	mux.HandleFunc("GET /api/inventory", s.protected(s.handleInventoryGet))
	mux.HandleFunc("POST /api/inventory", s.protected(s.handleInventoryUpsert))
	mux.HandleFunc("DELETE /api/inventory/{id}", s.protected(s.handleInventoryRemove))

	mux.HandleFunc("GET /api/models", s.protected(s.handleModels))
	mux.HandleFunc("GET /api/progress", s.protected(s.handleProgress))
	mux.HandleFunc("GET /api/prompt", s.protected(s.handlePromptGet))
	mux.HandleFunc("POST /api/prompt", s.protected(s.handlePromptPost))
	mux.HandleFunc("GET /api/prompt/history", s.protected(s.handlePromptHistory))
	mux.HandleFunc("DELETE /api/prompt/history/{id}", s.protected(s.handlePromptHistoryDelete))
	mux.HandleFunc("POST /api/analyze", s.protected(s.handleAnalyze))

	// Process ledger: the audit log and the deferred job queue share one table.
	mux.HandleFunc("GET /api/events", s.protected(s.handleEventsList))
	mux.HandleFunc("POST /api/events", s.protected(s.handleEventEnqueue))
	mux.HandleFunc("POST /api/events/{id}/send", s.protected(s.handleEventSend))
	mux.HandleFunc("DELETE /api/events", s.protected(s.handleEventsClear))
	mux.HandleFunc("DELETE /api/events/{id}", s.protected(s.handleEventDelete))

	// Questions: the analysis raises them under .ai-context/questions/; the UI
	// lists them and records the user's answer. It never authors a question.
	mux.HandleFunc("GET /api/questions", s.protected(s.handleQuestionsList))
	mux.HandleFunc("GET /api/questions/{id}", s.protected(s.handleQuestionGet))
	mux.HandleFunc("POST /api/questions/{id}/answer", s.protected(s.handleQuestionAnswer))

	// Rewrite: a Kanban of tickets. A curated migration is only offered as an
	// upgrade over the detected stack; a user can also create their own ticket.
	// The user moves a ticket Evaluate -> Todo; the scheduler picks a Todo ticket
	// up and drives it to Done. Reopening a Done ticket needs a reason.
	mux.HandleFunc("GET /api/rewrite", s.protected(s.handleRewriteGet))
	mux.HandleFunc("POST /api/rewrite/cards", s.protected(s.handleRewriteAdd))
	mux.HandleFunc("POST /api/rewrite/tickets", s.protected(s.handleRewriteTicket))
	mux.HandleFunc("POST /api/rewrite/cards/{id}/move", s.protected(s.handleRewriteMove))
	mux.HandleFunc("POST /api/rewrite/cards/{id}/reopen", s.protected(s.handleRewriteReopen))
	mux.HandleFunc("DELETE /api/rewrite/cards/{id}", s.protected(s.handleRewriteRemove))

	// Skill management: browse and edit the skills in the project's AI tool dir.
	mux.HandleFunc("GET /api/skills", s.protected(s.handleSkillsList))
	mux.HandleFunc("GET /api/skills/{path...}", s.protected(s.handleSkillGet))
	mux.HandleFunc("PUT /api/skills/{path...}", s.protected(s.handleSkillPut))
	mux.HandleFunc("DELETE /api/skills/{path...}", s.protected(s.handleSkillDelete))

	// Machine Context API for external tools and AI agents. It is read-mostly
	// and guarded by a bearer key when one is configured; health is public.
	mux.HandleFunc("GET /v1/health", s.handleV1Health)
	mux.HandleFunc("GET /v1", s.bearer(s.handleV1Describe))
	mux.HandleFunc("GET /v1/documents", s.bearer(s.handleV1Documents))
	mux.HandleFunc("GET /v1/documents/{id}", s.bearer(s.handleV1Document))
	mux.HandleFunc("GET /v1/tickets", s.bearer(s.handleV1Tickets))
	mux.HandleFunc("POST /v1/search", s.bearer(s.handleV1Search))
	mux.HandleFunc("POST /v1/index", s.bearer(s.handleV1Index))

	// MCP over the Streamable HTTP transport, so one `ctxforge serve` covers the
	// UI, /api, /v1 and MCP. It shares the store and is guarded by the same
	// bearer key as /v1. Stdio clients still register `ctxforge mcp`.
	mux.HandleFunc("POST /mcp", s.bearer(s.mcp.HTTP))

	// Everything else is the SPA.
	mux.HandleFunc("/", s.serveUI)
	return mux
}

// protected wraps a handler with the session check.
func (s *Server) protected(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.authenticated(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "locked"})
			return
		}
		h(w, r)
	}
}

func (s *Server) authenticated(r *http.Request) bool {
	if s.local {
		return true
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.sessions[c.Value]
	if !ok || time.Now().After(exp) {
		delete(s.sessions, c.Value)
		return false
	}
	return true
}

func (s *Server) issueSession() (string, time.Time) {
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	token := hex.EncodeToString(buf)
	exp := time.Now().Add(sessionTTL)
	s.mu.Lock()
	s.sessions[token] = exp
	s.mu.Unlock()
	return token, exp
}

// IsLoopback reports whether a bind host is loopback-only, which lets the
// server stay open to the local machine without a PIN.
func IsLoopback(host string) bool {
	if host == "" || host == "localhost" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	// A hostname other than localhost is treated as exposed.
	return false
}

// serveUI serves embedded assets, falling back to index.html for SPA routes.
func (s *Server) serveUI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	upath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if upath == "" || upath == "." {
		upath = "index.html"
	}
	if f, err := s.dist.Open(upath); err == nil {
		f.Close()
		http.FileServer(http.FS(s.dist)).ServeHTTP(w, r)
		return
	}
	// Unknown path: serve the SPA shell for extension-less routes.
	if path.Ext(upath) != "" {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(s.dist, "index.html")
	if err != nil {
		http.Error(w, "ui not built", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

// PINMatches compares a candidate PIN in constant time.
func (s *Server) pinMatches(candidate string) bool {
	if s.pin == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(candidate), []byte(s.pin)) == 1
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
