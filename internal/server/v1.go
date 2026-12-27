package server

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

// Version is the Context API version reported by health and describe.
const Version = "v1"

// bearer enforces the API key on the machine API when one is configured.
func (s *Server) bearer(h http.HandlerFunc) http.HandlerFunc {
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

func (s *Server) handleV1Health(w http.ResponseWriter, r *http.Request) {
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
		"embedding_model": s.embeddingModel(),
	})
}

// handleV1Describe returns a machine-readable description of the API, including
// how to authenticate and what each endpoint returns. This is what an
// integrating AI reads to learn how to call the API for more context.
func (s *Server) handleV1Describe(w http.ResponseWriter, r *http.Request) {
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

func (s *Server) handleV1Documents(w http.ResponseWriter, r *http.Request) {
	docs, err := s.store.ListDocuments()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, docs)
}

func (s *Server) handleV1Document(w http.ResponseWriter, r *http.Request) {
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

func (s *Server) handleV1Tickets(w http.ResponseWriter, r *http.Request) {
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

func (s *Server) handleV1Search(w http.ResponseWriter, r *http.Request) {
	var body queryRequest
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
	vec, err := s.pipeline.LLM.Embed(ctx, s.embeddingModel(), body.Text)
	if err != nil {
		// Only the query embedding failed; the corpus is already embedded, so
		// answer lexically instead of rejecting the request.
		s.record("query.embed_unavailable", "query embedding unavailable; answering lexically", "error", truncate(body.Text, 80), err.Error())
		vec = nil
	}
	hits, err := s.searchKnowledge(ctx, body.Text, vec, body.Roles, body.ScopeID, body.Limit)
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

func (s *Server) handleV1Index(w http.ResponseWriter, r *http.Request) {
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
	opts.EmbeddingModel = s.embeddingModel()
	info, err := s.pipeline.Persist(ctx, s.store, doc, opts)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	s.syncDocumentVectors(ctx, doc.ID)
	s.searcher.Invalidate()
	writeJSON(w, http.StatusOK, info)
}
