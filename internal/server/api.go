package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tsiract/ctxforge/internal/extract"
	"github.com/tsiract/ctxforge/internal/rag"
	"github.com/tsiract/ctxforge/internal/retrieval"
	"github.com/tsiract/ctxforge/internal/store"
)

const maxUploadBytes = 32 << 20

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

func splitList(csv string) []string {
	if strings.TrimSpace(csv) == "" {
		return nil
	}
	parts := strings.Split(csv, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// ---- session ----

func (s *Server) handleSessionGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"local":         s.local,
		"host":          s.host,
		"needsPin":      !s.local,
		"authenticated": s.authenticated(r),
	})
}

func (s *Server) handleSessionPost(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PIN string `json:"pin"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid request body"))
		return
	}
	if s.local {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if !s.pinMatches(strings.TrimSpace(body.PIN)) {
		writeErr(w, http.StatusUnauthorized, errors.New("incorrect PIN"))
		return
	}
	token, exp := s.issueSession()
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  exp,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.mu.Lock()
		delete(s.sessions, c.Value)
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- settings ----

func (s *Server) setting(key, fallback string) string {
	v, err := s.store.GetKV(key, fallback)
	if err != nil || v == "" {
		return fallback
	}
	return v
}

// llmURL returns the configured local LLM base URL, falling back to the legacy
// `ollamaUrl` key so an older install keeps working, then to the local default.
func (s *Server) llmURL() string {
	if v := s.setting("llmUrl", ""); v != "" {
		return v
	}
	if v := s.setting("ollamaUrl", ""); v != "" {
		return v
	}
	return "http://localhost:11434"
}

// cloudOCR returns the paid/cloud vision OCR provider the user configured.
func (s *Server) cloudOCR() rag.CloudOCRConfig {
	return rag.CloudOCRConfig{
		BaseURL: s.setting("ocrCloudUrl", ""),
		APIKey:  s.setting("ocrCloudKey", ""),
		Model:   s.setting("ocrCloudModel", ""),
	}
}

// n8nURL returns the shared n8n base URL every integration runs against. It is
// set once in Settings, so the Integrations page never asks per integration.
func (s *Server) n8nURL() string { return s.setting("n8nUrl", "http://localhost:5678") }

// embeddingModel is the model retrieval embeds and addresses its collection
// with. The recorded setting — what the stored chunks were actually embedded
// with — wins when present, so a provider change never reads the wrong
// collection. Before anything is indexed it falls back to the configured
// pipeline's model, then to the local default.
func (s *Server) embeddingModel() string {
	if v := s.setting("embeddingModel", ""); v != "" {
		return v
	}
	if s.pipeline != nil {
		if m := s.pipeline.EmbeddingModel(); m != "" {
			return m
		}
	}
	return "nomic-embed-text"
}

func (s *Server) ocrModel() string  { return s.setting("ocrModel", "llava") }
func (s *Server) ocrEngine() string { return s.setting("ocrEngine", "plain") }

type settingsPayload struct {
	LLMURL         string                     `json:"llmUrl"`
	LegacyLLMURL   string                     `json:"ollamaUrl"` // accepted alias for llmUrl
	EmbeddingModel string                     `json:"embeddingModel"`
	ChatModel      string                     `json:"chatModel"`
	OCRModel       string                     `json:"ocrModel"`
	OCREngine      string                     `json:"ocrEngine"`
	OCRCloudURL    string                     `json:"ocrCloudUrl"`
	OCRCloudKey    string                     `json:"ocrCloudKey"`
	OCRCloudModel  string                     `json:"ocrCloudModel"`
	N8nURL         string                     `json:"n8nUrl"`
	AIWays         []aiWay                    `json:"aiWays"`
	DefaultWay     string                     `json:"defaultWay"`
	AIMapping      map[string]string          `json:"aiMapping"`
	AIActions      map[string]aiActionSetting `json:"aiActions"`
}

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	cloud := s.cloudOCR()
	ways := s.aiWays()
	writeJSON(w, http.StatusOK, map[string]any{
		"llmUrl":         s.llmURL(),
		"embeddingModel": s.embeddingModel(),
		"chatModel":      s.setting("chatModel", ""),
		"ocrModel":       s.ocrModel(),
		"ocrEngine":      s.ocrEngine(),
		"n8nUrl":         s.n8nURL(),
		"aiWays":         ways.Ways,
		"defaultWay":     ways.Default,
		"aiMapping":      ways.Mapping,
		"aiActions":      ways.Actions,
		"agentTools":     promptTools(),
		"plainOcrReady":  rag.OCRPlainAvailable(),
		"plainOcrNote":   rag.PlainOCRWarning,
		"cloudOcrReady":  cloud.Configured(),
		"ocrCloudUrl":    cloud.BaseURL,
		"ocrCloudModel":  cloud.Model,
		"hasOcrCloudKey": cloud.APIKey != "",
	})
}

func (s *Server) handleSettingsPost(w http.ResponseWriter, r *http.Request) {
	var body settingsPayload
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid settings"))
		return
	}
	// Accept the legacy `ollamaUrl` alias for the local LLM URL.
	llmURL := strings.TrimSpace(body.LLMURL)
	if llmURL == "" {
		llmURL = strings.TrimSpace(body.LegacyLLMURL)
	}
	if llmURL == "" {
		llmURL = "http://localhost:11434"
	}
	switch body.OCREngine {
	case "vision", "cloud":
	default:
		body.OCREngine = "plain"
	}
	n8nURL := strings.TrimSpace(body.N8nURL)
	if n8nURL == "" {
		n8nURL = "http://localhost:5678"
	}
	for k, v := range map[string]string{
		"llmUrl":         llmURL,
		"embeddingModel": strings.TrimSpace(body.EmbeddingModel),
		"chatModel":      strings.TrimSpace(body.ChatModel),
		"ocrModel":       strings.TrimSpace(body.OCRModel),
		"ocrEngine":      body.OCREngine,
		"ocrCloudUrl":    strings.TrimSpace(body.OCRCloudURL),
		"ocrCloudModel":  strings.TrimSpace(body.OCRCloudModel),
		"n8nUrl":         n8nURL,
	} {
		if err := s.store.SetKV(k, v); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	// An empty cloud key keeps the stored one, so the UI never echoes the secret.
	if k := strings.TrimSpace(body.OCRCloudKey); k != "" {
		if err := s.store.SetKV("ocrCloudKey", k); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	// AI ways — the ways, the default, the mapping and the per-action settings —
	// are one nested payload: a POST that omits them keeps the stored set, so a
	// partial settings write never wipes them.
	if body.AIWays != nil {
		if err := s.saveAIWays(body.AIWays, body.DefaultWay, body.AIMapping, body.AIActions); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	s.pipeline.LLM.BaseURL = strings.TrimRight(llmURL, "/")
	s.record("settings.save", "save settings", "done", "models", "chat="+body.ChatModel+" ocr="+body.OCREngine)
	s.handleSettingsGet(w, r)
}

// ---- facts ----

func (s *Server) handleFacts(w http.ResponseWriter, r *http.Request) {
	facts, err := extract.Extract(s.root, extract.Options{MaxFiles: 20000})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, facts)
}

// ---- knowledge ----

func (s *Server) handleDocuments(w http.ResponseWriter, r *http.Request) {
	docs, err := s.store.ListDocuments()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, docs)
}

func (s *Server) handleDeleteDocument(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.searcher.DropDocument(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := s.store.DeleteDocument(id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.searcher.Invalidate()
	s.record("knowledge.delete", "delete document", "done", id, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// syncDocumentVectors pushes a freshly indexed document into the vector store
// when it is enabled, so a new document is searchable without waiting for a
// full migration. A failure is recorded, not fatal: the document stays
// pending/error and a later `ctxforge rag sync` retries it.
func (s *Server) syncDocumentVectors(ctx context.Context, docID string) {
	if !s.searcher.VectorEnabled() {
		return
	}
	coll, ok := s.searcher.Collection()
	if !ok {
		return
	}
	sy := rag.NewSync(s.store, s.searcher.Vector(), coll)
	if _, err := sy.Document(ctx, docID, 0); err != nil {
		s.record("vector.sync", "vector sync failed", "error", docID, err.Error())
	}
}

// process builds chunks and persists a document using the configured OCR engine.
func (s *Server) process(ctx context.Context, doc *rag.Document) (store.DocumentInfo, error) {
	return s.processWith(ctx, doc, "")
}

// processWith is process with a per-request OCR engine override: "plain" for
// the local image-to-text engine, "vision" for the local LLM vision model, or
// "cloud" for the configured paid provider.
func (s *Server) processWith(ctx context.Context, doc *rag.Document, ocrEngine string) (store.DocumentInfo, error) {
	opts := rag.DefaultBuildOptions()
	opts.EmbeddingModel = s.embeddingModel()
	opts.OCRModel = s.ocrModel()
	opts.CloudOCR = s.cloudOCR()
	if ocrEngine == "" {
		ocrEngine = s.ocrEngine()
	}
	switch ocrEngine {
	case "vision", "cloud":
	default:
		ocrEngine = "plain"
	}
	opts.OCREngine = ocrEngine
	info, err := s.pipeline.Persist(ctx, s.store, doc, opts)
	if err != nil {
		return info, err
	}
	// Push the new chunks into the vector index so the document is searchable
	// immediately; a failure is recorded and left pending for `rag sync`.
	s.syncDocumentVectors(ctx, doc.ID)
	s.searcher.Invalidate()
	return info, nil
}

type addTextRequest struct {
	ID      string      `json:"id"`
	Content string      `json:"content"`
	Scope   store.Scope `json:"scope"`
}

func (s *Server) handleAddText(w http.ResponseWriter, r *http.Request) {
	var body addTextRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid note"))
		return
	}
	if strings.TrimSpace(body.Content) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("note is empty"))
		return
	}
	id := sanitizeID(body.ID)
	if id == "" {
		id = fmt.Sprintf("note-%d", time.Now().Unix())
	}
	doc := &rag.Document{
		ID:      id,
		Source:  "note:" + id,
		Type:    "text",
		Content: body.Content,
		Scope:   rag.Scope{ID: body.Scope.ID, Roles: body.Scope.Roles},
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	info, err := s.process(ctx, doc)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	s.record("knowledge.add", "index note", "done", id, fmt.Sprintf("%d chunks", info.Chunks))
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("upload too large or malformed"))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("missing file field"))
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if len(data) > maxUploadBytes {
		writeErr(w, http.StatusRequestEntityTooLarge, errors.New("file exceeds 32 MiB"))
		return
	}

	docType := strings.TrimSpace(r.FormValue("type"))
	if docType == "" || docType == "auto" {
		docType = detectType(header.Filename)
	}
	scope := store.Scope{ID: strings.TrimSpace(r.FormValue("scopeId")), Roles: splitList(r.FormValue("scopeRoles"))}
	// OCR choice for images: the local image-to-text engine or the vision model.
	ocrEngine := strings.TrimSpace(r.FormValue("ocrEngine"))

	id := sanitizeID(header.Filename)
	doc := &rag.Document{
		ID:     id,
		Source: header.Filename,
		Type:   docType,
		Scope:  rag.Scope{ID: scope.ID, Roles: scope.Roles},
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()

	switch docType {
	case "pdf":
		tmp, err := os.CreateTemp("", "ctxforge-*.pdf")
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		defer os.Remove(tmp.Name())
		if _, err = tmp.Write(data); err != nil {
			tmp.Close()
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		tmp.Close()
		doc.Source = tmp.Name()
	case "image":
		doc.Content = rag.DecodeImageBase64(data)
	default:
		doc.Content = string(data)
	}

	info, err := s.processWith(ctx, doc, ocrEngine)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	info.Source = header.Filename

	s.record("knowledge.upload", "upload "+docType, "done", header.Filename, "ocr="+engineLabel(ocrEngine))
	writeJSON(w, http.StatusOK, map[string]any{"document": info})
}

// engineLabel normalizes an OCR engine choice for audit detail.
func engineLabel(engine string) string {
	switch engine {
	case "vision", "cloud":
		return engine
	default:
		return "plain"
	}
}

type queryRequest struct {
	Text    string   `json:"text"`
	Roles   []string `json:"roles"`
	ScopeID string   `json:"scopeId,omitempty"`
	Limit   int      `json:"limit"`
}

// searchKnowledge runs the unified retrieval pipeline: the Qdrant-backed
// hybrid index when it is enabled and reachable, and the SQLite brute-force
// path otherwise. A degraded answer (the dense vector index did not contribute
// — the embedder was unavailable, or the vector store was configured but
// unreachable) is recorded as an event rather than being hidden, so retrieval
// never silently pretends the dense index answered.
func (s *Server) searchKnowledge(ctx context.Context, text string, vec []float32, roles []string, scopeID string, limit int) ([]store.Hit, error) {
	hits, degraded, err := s.searcher.Search(ctx, retrieval.Request{
		Vector:  vec,
		Text:    text,
		Roles:   roles,
		ScopeID: scopeID,
		Limit:   limit,
	})
	if err != nil {
		return nil, err
	}
	if degraded {
		reason := "qdrant unreachable"
		if len(vec) == 0 {
			reason = "embedder unavailable; lexical-only"
		}
		s.record("vector.unavailable", "retrieval degraded without the dense index", "error", truncate(text, 80), reason)
	}
	return hits, nil
}

func (s *Server) handleQuery(w http.ResponseWriter, r *http.Request) {
	var body queryRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid query"))
		return
	}
	if strings.TrimSpace(body.Text) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("query text is empty"))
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
	s.record("knowledge.query", "query knowledge base", "done", truncate(body.Text, 80), fmt.Sprintf("%d hits", len(hits)))
	writeJSON(w, http.StatusOK, hits)
}

func detectType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pdf":
		return "pdf"
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
		return "image"
	default:
		return "text"
	}
}

func sanitizeID(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if name = filepath.Base(name); name == "." || name == string(filepath.Separator) {
		return ""
	}
	name = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		case r == '.', r == '-', r == '_', r == ' ':
			return r
		default:
			return '_'
		}
	}, name)
	return strings.TrimSpace(name)
}
