// Package contextapi exposes the local Context Forge knowledge store over HTTP
// so an external AI tool can retrieve project context. It is read-mostly and
// guarded by a bearer token when one is configured.
//
// The API is the integration point for tools that are not MCP-aware. MCP-aware
// clients use the sibling mcpserver package; that server points callers back
// here (via the "context_api" tool) when they want raw HTTP access.
package contextapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/tsiract/ctxforge/internal/rag"
	"github.com/tsiract/ctxforge/internal/store"
)

// Version is reported by health and describe so clients can detect change.
const Version = "v1"

// Config configures the external context API.
type Config struct {
	StorePath      string
	OllamaURL      string
	EmbeddingModel string
	APIKey         string // when empty the API is unauthenticated (loopback use)
	Root           string
}

// Server serves project context over HTTP.
type Server struct {
	store      *store.Store
	pipeline   *rag.Pipeline
	embedModel string
	apiKey     string
	root       string
}

// New opens the store and prepares the API. It resolves the Ollama URL from the
// store when the caller does not supply one.
func New(cfg Config) (*Server, error) {
	st, err := store.Open(cfg.StorePath)
	if err != nil {
		return nil, err
	}
	ollamaURL := cfg.OllamaURL
	if ollamaURL == "" {
		if v, err := st.GetKV("ollamaUrl", ""); err == nil && v != "" {
			ollamaURL = v
		}
	}
	if ollamaURL == "" {
		ollamaURL = "http://localhost:11434"
	}
	model := cfg.EmbeddingModel
	if model == "" {
		if v, err := st.GetKV("embeddingModel", ""); err == nil && v != "" {
			model = v
		}
	}
	if model == "" {
		model = "nomic-embed-text"
	}
	return &Server{
		store:      st,
		pipeline:   rag.NewPipeline(ollamaURL),
		embedModel: model,
		apiKey:     cfg.APIKey,
		root:       cfg.Root,
	}, nil
}

// Close releases the store.
func (s *Server) Close() error { return s.store.Close() }

// Handler builds the API routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", s.handleHealth)
	mux.HandleFunc("GET /v1", s.auth(s.handleDescribe))
	mux.HandleFunc("GET /v1/documents", s.auth(s.handleDocuments))
	mux.HandleFunc("GET /v1/documents/{id}", s.auth(s.handleDocument))
	mux.HandleFunc("GET /v1/tickets", s.auth(s.handleTickets))
	mux.HandleFunc("POST /v1/search", s.auth(s.handleSearch))
	mux.HandleFunc("POST /v1/index", s.auth(s.handleIndex))
	return mux
}

// auth enforces the bearer token when one is configured.
func (s *Server) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.apiKey != "" {
			key := apiKeyFrom(r)
			if subtle.ConstantTimeCompare([]byte(key), []byte(s.apiKey)) != 1 {
				writeErr(w, http.StatusUnauthorized, errors.New("missing or invalid API key"))
				return
			}
		}
		h(w, r)
	}
}

func apiKeyFrom(r *http.Request) string {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	return strings.TrimSpace(r.Header.Get("X-API-Key"))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	chunks, err := s.store.CountChunks()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":          "ok",
		"version":         Version,
		"chunks":          chunks,
		"authenticated":   s.apiKey != "",
		"embedding_model": s.embedModel,
	})
}

// Describe returns a machine-readable description of the API, including how to
// authenticate and what each endpoint returns. This is what an integrating AI
// reads to learn how to call the API for more context.
func (s *Server) handleDescribe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name":    "Context Forge Context API",
		"version": Version,
		"auth": map[string]any{
			"type":        "bearer",
			"header":      "Authorization: Bearer <key>",
			"alternative": "X-API-Key: <key>",
			"required":    s.apiKey != "",
		},
		"content_types": map[string]string{
			"search":    "POST /v1/search body {\"text\": string, \"roles\"?: []string, \"limit\"?: int} -> [{document_id, chunk_id, content, score, source, type, metadata}]",
			"documents": "GET /v1/documents -> [{id, source, type, scope, chunks, created_at, metadata}]",
			"document":  "GET /v1/documents/{id} -> the single document above",
			"tickets":   "GET /v1/tickets -> {groups:{epic[],parent[],subtask[],task[]}, tickets[]}",
			"index":     "POST /v1/index body document -> indexed document info",
			"health":    "GET /v1/health (no auth)",
		},
		"citations": "Every search hit carries source, type and metadata so answers can cite provenance.",
	})
}

func (s *Server) handleDocuments(w http.ResponseWriter, r *http.Request) {
	docs, err := s.store.ListDocuments()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, docs)
}

func (s *Server) handleDocument(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	docs, err := s.store.ListDocuments()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	for _, d := range docs {
		if d.ID == id {
			writeJSON(w, http.StatusOK, d)
			return
		}
	}
	writeErr(w, http.StatusNotFound, errors.New("document not found"))
}

// ticketTypes are the document types that carry a hierarchy.
var ticketTypes = map[string]bool{"jira": true, "github": true, "gitlab": true, "trello": true}

func (s *Server) handleTickets(w http.ResponseWriter, r *http.Request) {
	docs, err := s.store.ListDocuments()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	groups := map[string][]store.DocumentInfo{
		rag.KindEpic:    {},
		rag.KindParent:  {},
		rag.KindSubtask: {},
		rag.KindTask:    {},
	}
	tickets := []store.DocumentInfo{}
	for _, d := range docs {
		if !ticketTypes[d.Type] {
			continue
		}
		tickets = append(tickets, d)
		kind := d.Metadata["kind"]
		if _, ok := groups[kind]; !ok {
			kind = rag.KindTask
		}
		groups[kind] = append(groups[kind], d)
	}
	writeJSON(w, http.StatusOK, map[string]any{"tickets": tickets, "groups": groups})
}

type searchRequest struct {
	Text  string   `json:"text"`
	Roles []string `json:"roles"`
	Limit int      `json:"limit"`
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	var body searchRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid search request"))
		return
	}
	if strings.TrimSpace(body.Text) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("search text is empty"))
		return
	}
	if body.Limit <= 0 {
		body.Limit = 8
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	vec, err := s.pipeline.Ollama.Embed(ctx, s.embedModel, body.Text)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	hits, err := s.store.Search(vec, body.Roles, body.Limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	writeJSON(w, http.StatusOK, hits)
}

type indexRequest struct {
	ID       string            `json:"id"`
	Type     string            `json:"type"`
	Content  string            `json:"content"`
	Source   string            `json:"source"`
	Scope    store.Scope       `json:"scope"`
	Metadata map[string]string `json:"metadata"`
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	var body indexRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid index request"))
		return
	}
	if strings.TrimSpace(body.ID) == "" || strings.TrimSpace(body.Content) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("index requires id and content"))
		return
	}
	docType := strings.TrimSpace(body.Type)
	if docType == "" {
		docType = "text"
	}
	doc := &rag.Document{
		ID:       body.ID,
		Source:   body.Source,
		Type:     docType,
		Content:  body.Content,
		Metadata: body.Metadata,
		Scope:    rag.Scope{ID: body.Scope.ID, Roles: body.Scope.Roles},
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	opts := rag.DefaultBuildOptions()
	opts.EmbeddingModel = s.embedModel
	info, err := s.pipeline.Persist(ctx, s.store, doc, opts)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}
