package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// serve issues one request against the server's handler tree and returns the
// recorded response. It is the single entry point every handler test uses.
func serve(srv *Server, method, target, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

// decodeJSON fails the test when the recorded body is not the expected JSON.
func decodeJSON(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
}

// fakeOllama stands in for a local Ollama server so indexing and retrieval tests
// run without a model backend. It answers embeddings, tags and generate.
func fakeOllama(t *testing.T) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/api/embeddings"):
			_ = json.NewEncoder(w).Encode(map[string]any{"embedding": []float32{0.1, 0.2, 0.3, 0.4}})
		case strings.HasSuffix(r.URL.Path, "/api/tags"):
			_ = json.NewEncoder(w).Encode(map[string]any{"models": []map[string]string{{"name": "nomic-embed-text"}}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"response": "ok", "done": true})
		}
	}))
	t.Cleanup(ts.Close)
	return ts
}

// newEmbeddingServer builds a loopback test server whose Ollama client points at
// a fake backend, so the indexing path succeeds without a real model.
func newEmbeddingServer(t *testing.T) *Server {
	t.Helper()
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	srv.pipeline.Ollama.BaseURL = fakeOllama(t).URL
	return srv
}

// docInfo mirrors store.DocumentInfo so tests decode it without importing store.
type docInfo struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Type   string `json:"type"`
	Chunks int    `json:"chunks"`
	Scope  struct {
		ID    string   `json:"id"`
		Roles []string `json:"roles"`
	} `json:"scope"`
}

// eventRow is the subset of an audit event these tests assert on.
type eventRow struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
}

// searchHit is the subset of a retrieval hit these tests assert on.
type searchHit struct {
	DocumentID string  `json:"document_id"`
	Content    string  `json:"content"`
	Score      float64 `json:"score"`
}

// ---- settings ----

// TestSettingsGet covers GET /api/settings returning the documented defaults,
// including the safe plain-OCR default and its warning note.
func TestSettingsGet(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/settings", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		OllamaURL      string `json:"ollamaUrl"`
		EmbeddingModel string `json:"embeddingModel"`
		OCREngine      string `json:"ocrEngine"`
		PlainOcrNote   string `json:"plainOcrNote"`
	}
	decodeJSON(t, rec, &body)
	if body.OllamaURL != "http://localhost:11434" {
		t.Fatalf("ollamaUrl = %q, want default", body.OllamaURL)
	}
	if body.EmbeddingModel == "" || body.OCREngine != "plain" || body.PlainOcrNote == "" {
		t.Fatalf("unexpected settings: %+v", body)
	}
}

// TestSettingsPostEcho covers POST /api/settings storing and echoing values back.
func TestSettingsPostEcho(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/settings",
		`{"ollamaUrl":"http://127.0.0.1:12345","embeddingModel":"nomic-embed-text","chatModel":"llama3","ocrModel":"llava","ocrEngine":"vision"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		OllamaURL      string `json:"ollamaUrl"`
		EmbeddingModel string `json:"embeddingModel"`
		ChatModel      string `json:"chatModel"`
		OCREngine      string `json:"ocrEngine"`
	}
	decodeJSON(t, rec, &body)
	if body.OllamaURL != "http://127.0.0.1:12345" || body.EmbeddingModel != "nomic-embed-text" ||
		body.ChatModel != "llama3" || body.OCREngine != "vision" {
		t.Fatalf("unexpected echo: %+v", body)
	}
}

// TestSettingsPostDefaultsOllamaAndOCR covers the two normalization rules: an
// empty Ollama URL falls back to the local default and any engine other than
// "vision" is forced to the plain local engine.
func TestSettingsPostDefaultsOllamaAndOCR(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/settings", `{"ollamaUrl":"","ocrEngine":"weird"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		OllamaURL string `json:"ollamaUrl"`
		OCREngine string `json:"ocrEngine"`
	}
	decodeJSON(t, rec, &body)
	if body.OllamaURL != "http://localhost:11434" {
		t.Fatalf("ollamaUrl = %q, want default", body.OllamaURL)
	}
	if body.OCREngine != "plain" {
		t.Fatalf("ocrEngine = %q, want forced plain", body.OCREngine)
	}
}

// TestSettingsPostInvalidJSON covers the 400 returned for a malformed body.
func TestSettingsPostInvalidJSON(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/settings", `{not-json`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

// TestSettingsPostRecordsAuditEvent covers the settings.save event written to
// the audit log by a successful save.
func TestSettingsPostRecordsAuditEvent(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	serve(srv, http.MethodPost, "/api/settings", `{"chatModel":"llama3","ocrEngine":"plain"}`)
	rec := serve(srv, http.MethodGet, "/api/events?kind=settings.save", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("events status = %d, want 200", rec.Code)
	}
	var body struct {
		Events []eventRow `json:"events"`
	}
	decodeJSON(t, rec, &body)
	for _, e := range body.Events {
		if e.Kind != "settings.save" {
			t.Fatalf("unexpected kind %q in filtered events", e.Kind)
		}
	}
	if len(body.Events) == 0 {
		t.Fatal("no settings.save audit event recorded")
	}
}

// ---- facts ----

// TestFactsGet covers GET /api/facts succeeding on a valid project root.
func TestFactsGet(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/facts", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}

// ---- knowledge ----

// TestKnowledgeDocumentsList covers GET /api/knowledge/documents returning an
// (empty) array on a fresh store.
func TestKnowledgeDocumentsList(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/knowledge/documents", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var docs []docInfo
	decodeJSON(t, rec, &docs)
	if len(docs) != 0 {
		t.Fatalf("expected no documents, got %+v", docs)
	}
}

// TestKnowledgeAddTextAndDelete covers indexing a note, listing it, and then
// removing it via DELETE /api/knowledge/documents/{id}.
func TestKnowledgeAddTextAndDelete(t *testing.T) {
	srv := newEmbeddingServer(t)
	rec := serve(srv, http.MethodPost, "/api/knowledge/text",
		`{"id":"note-1","content":"hello world","scope":{"id":"s1","roles":["team"]}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("add status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var added docInfo
	decodeJSON(t, rec, &added)
	if added.ID != "note-1" || added.Type != "text" || added.Chunks < 1 || added.Scope.ID != "s1" {
		t.Fatalf("unexpected document: %+v", added)
	}

	list := serve(srv, http.MethodGet, "/api/knowledge/documents", "")
	var docs []docInfo
	decodeJSON(t, list, &docs)
	if !containsDoc(docs, "note-1") {
		t.Fatalf("note-1 missing from listing: %+v", docs)
	}

	del := serve(srv, http.MethodDelete, "/api/knowledge/documents/note-1", "")
	if del.Code != http.StatusOK {
		t.Fatalf("delete status = %d, want 200", del.Code)
	}
	var ok struct {
		OK bool `json:"ok"`
	}
	decodeJSON(t, del, &ok)
	if !ok.OK {
		t.Fatalf("delete did not report ok: %s", del.Body.String())
	}

	after := serve(srv, http.MethodGet, "/api/knowledge/documents", "")
	docs = nil
	decodeJSON(t, after, &docs)
	if containsDoc(docs, "note-1") {
		t.Fatalf("note-1 still present after delete: %+v", docs)
	}
}

// TestKnowledgeAddTextEmptyContent covers the 400 returned when a note is blank.
func TestKnowledgeAddTextEmptyContent(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/knowledge/text", `{"id":"x","content":"   "}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "note is empty") {
		t.Fatalf("error = %q, want 'note is empty'", rec.Body.String())
	}
}

// TestKnowledgeQuery covers POST /api/knowledge/query returning scored hits for
// an indexed note.
func TestKnowledgeQuery(t *testing.T) {
	srv := newEmbeddingServer(t)
	add := serve(srv, http.MethodPost, "/api/knowledge/text",
		`{"id":"k-1","content":"the quick brown fox","scope":{"id":"s1"}}`)
	if add.Code != http.StatusOK {
		t.Fatalf("seed status = %d: %s", add.Code, add.Body.String())
	}
	rec := serve(srv, http.MethodPost, "/api/knowledge/query", `{"text":"fox","roles":[],"limit":5}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("query status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var hits []searchHit
	decodeJSON(t, rec, &hits)
	if len(hits) != 1 || hits[0].DocumentID != "k-1" || hits[0].Score <= 0 || hits[0].Content == "" {
		t.Fatalf("unexpected hits: %+v", hits)
	}
}

// TestKnowledgeQueryEmptyText covers the 400 returned for an empty query.
func TestKnowledgeQueryEmptyText(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/knowledge/query", `{"text":"  "}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

// containsDoc reports whether the named document is present in the listing.
func containsDoc(docs []docInfo, id string) bool {
	for _, d := range docs {
		if d.ID == id {
			return true
		}
	}
	return false
}

// ---- integrations ----

// TestIntegrationsGetDefaults covers GET /api/integrations returning the two
// integration views with empty defaults on a fresh store.
func TestIntegrationsGetDefaults(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/integrations", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body integrationsView
	decodeJSON(t, rec, &body)
	if body.Jira.HasToken || body.Jira.BaseURL != "" || body.Confluence.HasToken {
		t.Fatalf("unexpected default integrations: %+v", body)
	}
}

// TestIntegrationsPostEcho covers POST /api/integrations saving both trackers
// and echoing them back (tokens are reported through hasToken, never echoed).
func TestIntegrationsPostEcho(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/integrations",
		`{"jira":{"baseUrl":"https://acme.atlassian.net","email":"a@acme.io","token":"tok-jira","scopeId":"j1","scopeRoles":"team,ops"},`+
			`"confluence":{"baseUrl":"https://wiki.acme.io","email":"b@acme.io","token":"tok-conf","scopeId":"c1","scopeRoles":"eng"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body integrationsView
	decodeJSON(t, rec, &body)
	if body.Jira.BaseURL != "https://acme.atlassian.net" || !body.Jira.HasToken || body.Jira.ScopeRoles != "team,ops" {
		t.Fatalf("unexpected jira echo: %+v", body.Jira)
	}
	if body.Confluence.BaseURL != "https://wiki.acme.io" || !body.Confluence.HasToken || body.Confluence.ScopeRoles != "eng" {
		t.Fatalf("unexpected confluence echo: %+v", body.Confluence)
	}

	// The values are persisted, so a following GET returns them.
	get := serve(srv, http.MethodGet, "/api/integrations", "")
	var persisted integrationsView
	decodeJSON(t, get, &persisted)
	if persisted.Jira.BaseURL != "https://acme.atlassian.net" || persisted.Confluence.ScopeID != "c1" {
		t.Fatalf("integrations not persisted: %+v", persisted)
	}
}

// TestIntegrationsPostInvalidJSON covers the 400 returned for a malformed body.
func TestIntegrationsPostInvalidJSON(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/integrations", `{oops`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

// ---- models ----

// TestModelsGet covers GET /api/models always returning the three model buckets.
func TestModelsGet(t *testing.T) {
	srv := newEmbeddingServer(t)
	rec := serve(srv, http.MethodGet, "/api/models", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		Embedding []string `json:"embedding"`
		Chat      []string `json:"chat"`
		Vision    []string `json:"vision"`
	}
	decodeJSON(t, rec, &body)
	if body.Embedding == nil || body.Chat == nil || body.Vision == nil {
		t.Fatalf("model buckets missing: %s", rec.Body.String())
	}
}

// ---- prompt ----

// TestPromptGetDefault covers GET /api/prompt defaulting to the Claude Code
// template with a populated tool and feature catalog.
func TestPromptGetDefault(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/prompt", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		Tool     string            `json:"tool"`
		Label    string            `json:"label"`
		CLI      string            `json:"cli"`
		Template string            `json:"template"`
		Tools    []json.RawMessage `json:"tools"`
		Features []json.RawMessage `json:"features"`
	}
	decodeJSON(t, rec, &body)
	if body.Tool != "claude" || body.Label == "" || body.Template == "" {
		t.Fatalf("unexpected prompt header: %+v", body)
	}
	if len(body.Tools) == 0 || len(body.Features) == 0 {
		t.Fatalf("prompt catalog empty: tools=%d features=%d", len(body.Tools), len(body.Features))
	}
}

// TestPromptGetToolParam covers GET /api/prompt honoring the ?tool= selection.
func TestPromptGetToolParam(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/prompt?tool=copilot", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		Tool     string `json:"tool"`
		Template string `json:"template"`
	}
	decodeJSON(t, rec, &body)
	if body.Tool != "copilot" || body.Template == "" {
		t.Fatalf("unexpected tool selection: %+v", body)
	}
}

// TestPromptPost covers POST /api/prompt queuing a resolved prompt.
func TestPromptPost(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/prompt", `{"tool":"claude","resolved":"analyze this","queue":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		EventID string `json:"eventId"`
		Status  string `json:"status"`
	}
	decodeJSON(t, rec, &body)
	if body.EventID == "" || body.Status != "queued" {
		t.Fatalf("unexpected prompt response: %+v", body)
	}
}

// TestPromptPostEmptyResolved covers the 400 returned for an empty prompt.
func TestPromptPostEmptyResolved(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/prompt", `{"tool":"claude","resolved":"   "}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

// TestPromptPostUnknownTool covers the 400 returned for an unknown tool.
func TestPromptPostUnknownTool(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/prompt", `{"tool":"nonexistent","resolved":"x"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

// TestPromptHistoryAndDelete covers the history view built from the audit log
// and removal of one entry.
func TestPromptHistoryAndDelete(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	post := serve(srv, http.MethodPost, "/api/prompt", `{"tool":"claude","resolved":"do the thing"}`)
	var created struct {
		EventID string `json:"eventId"`
	}
	decodeJSON(t, post, &created)
	if created.EventID == "" {
		t.Fatal("prompt post returned no eventId")
	}

	rec := serve(srv, http.MethodGet, "/api/prompt/history", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("history status = %d, want 200", rec.Code)
	}
	var history struct {
		History []eventRow `json:"history"`
	}
	decodeJSON(t, rec, &history)
	if !containsEvent(history.History, created.EventID) {
		t.Fatalf("history missing %s: %+v", created.EventID, history.History)
	}

	del := serve(srv, http.MethodDelete, "/api/prompt/history/"+created.EventID, "")
	if del.Code != http.StatusOK {
		t.Fatalf("delete status = %d, want 200", del.Code)
	}
	var ok struct {
		OK bool `json:"ok"`
	}
	decodeJSON(t, del, &ok)
	if !ok.OK {
		t.Fatalf("delete did not report ok: %s", del.Body.String())
	}

	after := serve(srv, http.MethodGet, "/api/prompt/history", "")
	history.History = nil
	decodeJSON(t, after, &history)
	if containsEvent(history.History, created.EventID) {
		t.Fatalf("history still contains %s after delete", created.EventID)
	}
}

// containsEvent reports whether the named event id is present in the slice.
func containsEvent(events []eventRow, id string) bool {
	for _, e := range events {
		if e.ID == id {
			return true
		}
	}
	return false
}

// ---- events ----

// TestEventsList covers GET /api/events returning the ledger envelope.
func TestEventsList(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/events", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		Events []eventRow `json:"events"`
		Total  int        `json:"total"`
		Queued int        `json:"queued"`
		Kinds  []string   `json:"kinds"`
	}
	decodeJSON(t, rec, &body)
	if body.Events == nil || len(body.Kinds) == 0 {
		t.Fatalf("unexpected events envelope: %+v", body)
	}
}

// TestEventsFilterByKind covers the ?kind= filter returning only matching rows.
func TestEventsFilterByKind(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	post := serve(srv, http.MethodPost, "/api/events",
		`{"kind":"custom.kind","action":"do","subject":"s","detail":"d","delaySeconds":3600}`)
	if post.Code != http.StatusOK {
		t.Fatalf("enqueue status = %d, want 200: %s", post.Code, post.Body.String())
	}
	var created eventRow
	decodeJSON(t, post, &created)

	rec := serve(srv, http.MethodGet, "/api/events?kind=custom.kind", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200", rec.Code)
	}
	var body struct {
		Events []eventRow `json:"events"`
	}
	decodeJSON(t, rec, &body)
	if len(body.Events) == 0 {
		t.Fatal("expected at least one event for the filtered kind")
	}
	for _, e := range body.Events {
		if e.Kind != "custom.kind" {
			t.Fatalf("filter leaked kind %q", e.Kind)
		}
	}
}

// TestEventsFilterByStatus covers the ?status= filter. The event is deferred so
// it remains queued for the duration of the test.
func TestEventsFilterByStatus(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	post := serve(srv, http.MethodPost, "/api/events",
		`{"kind":"custom.kind","action":"do","subject":"s","detail":"d","delaySeconds":3600}`)
	var created eventRow
	decodeJSON(t, post, &created)

	rec := serve(srv, http.MethodGet, "/api/events?status=queued", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200", rec.Code)
	}
	var body struct {
		Events []eventRow `json:"events"`
	}
	decodeJSON(t, rec, &body)
	if !containsEvent(body.Events, created.ID) {
		t.Fatalf("queued event %s missing: %+v", created.ID, body.Events)
	}
	for _, e := range body.Events {
		if e.Status != "queued" {
			t.Fatalf("status filter leaked status %q", e.Status)
		}
	}
}

// TestEventEnqueueMissingKind covers the 400 returned when kind is absent.
func TestEventEnqueueMissingKind(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/events", `{"action":"do"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	rec = serve(srv, http.MethodPost, "/api/events", `{"kind":"  ","action":"do"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("blank kind status = %d, want 400", rec.Code)
	}
}

// TestEventDelete covers DELETE /api/events/{id} removing a single event.
func TestEventDelete(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	post := serve(srv, http.MethodPost, "/api/events",
		`{"kind":"custom.kind","action":"do","subject":"s","detail":"d","delaySeconds":3600}`)
	var created eventRow
	decodeJSON(t, post, &created)

	rec := serve(srv, http.MethodDelete, "/api/events/"+created.ID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, want 200", rec.Code)
	}
	var ok struct {
		OK bool `json:"ok"`
	}
	decodeJSON(t, rec, &ok)
	if !ok.OK {
		t.Fatalf("delete did not report ok: %s", rec.Body.String())
	}
}

// TestEventsClear covers DELETE /api/events clearing the whole ledger.
func TestEventsClear(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	serve(srv, http.MethodPost, "/api/events",
		`{"kind":"custom.kind","action":"do","subject":"s","detail":"d","delaySeconds":3600}`)

	rec := serve(srv, http.MethodDelete, "/api/events", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("clear status = %d, want 200", rec.Code)
	}
	var ok struct {
		OK bool `json:"ok"`
	}
	decodeJSON(t, rec, &ok)
	if !ok.OK {
		t.Fatalf("clear did not report ok: %s", rec.Body.String())
	}

	list := serve(srv, http.MethodGet, "/api/events", "")
	var body struct {
		Total int `json:"total"`
	}
	decodeJSON(t, list, &body)
	if body.Total != 0 {
		t.Fatalf("ledger not empty after clear: total=%d", body.Total)
	}
}

// ---- logout ----

// TestLogout covers POST /api/session/logout always reporting success.
func TestLogout(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/session/logout", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		OK bool `json:"ok"`
	}
	decodeJSON(t, rec, &body)
	if !body.OK {
		t.Fatalf("logout did not report ok: %s", rec.Body.String())
	}
}

// ---- rewrite ----

// TestRewriteGet covers GET /api/rewrite returning every section the board view
// needs: suggestion, catalog, board, plan, agents, defaultAgent, the ticket
// warning and the lifecycle columns.
func TestRewriteGet(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/rewrite", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body map[string]json.RawMessage
	decodeJSON(t, rec, &body)
	for _, key := range []string{"suggestion", "catalog", "board", "plan", "agents", "defaultAgent", "ticketWarning", "columns"} {
		if _, ok := body[key]; !ok {
			t.Fatalf("rewrite response missing %q: %s", key, rec.Body.String())
		}
	}
	var defaultAgent string
	if err := json.Unmarshal(body["defaultAgent"], &defaultAgent); err != nil || defaultAgent == "" {
		t.Fatalf("defaultAgent = %q (%v)", defaultAgent, err)
	}
	var columns []string
	if err := json.Unmarshal(body["columns"], &columns); err != nil {
		t.Fatalf("columns = %v", err)
	}
	wantCols := []string{"evaluate", "todo", "doing", "done"}
	if len(columns) != len(wantCols) {
		t.Fatalf("columns = %v, want %v", columns, wantCols)
	}
	for i := range wantCols {
		if columns[i] != wantCols[i] {
			t.Fatalf("columns = %v, want %v", columns, wantCols)
		}
	}
}

// ---- v1 ----

// TestV1SearchEmptyText covers POST /v1/search rejecting an empty query.
func TestV1SearchEmptyText(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/v1/search", `{"text":"  "}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

// TestV1IndexValidation covers POST /v1/index rejecting a missing id or content.
func TestV1IndexValidation(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/v1/index", `{"id":"","content":"x"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty id status = %d, want 400", rec.Code)
	}
	rec = serve(srv, http.MethodPost, "/v1/index", `{"id":"a","content":"  "}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty content status = %d, want 400", rec.Code)
	}
}

// TestV1IndexAndDocument covers indexing a document then reading it back via
// the single-document and listing endpoints.
func TestV1IndexAndDocument(t *testing.T) {
	srv := newEmbeddingServer(t)
	rec := serve(srv, http.MethodPost, "/v1/index",
		`{"id":"doc-1","type":"text","content":"hello v1","source":"src","scope":{"id":"s1","roles":["team"]}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("index status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var info docInfo
	decodeJSON(t, rec, &info)
	if info.ID != "doc-1" || info.Chunks < 1 || info.Source != "src" {
		t.Fatalf("unexpected indexed document: %+v", info)
	}

	one := serve(srv, http.MethodGet, "/v1/documents/doc-1", "")
	if one.Code != http.StatusOK {
		t.Fatalf("single document status = %d, want 200", one.Code)
	}
	var got docInfo
	decodeJSON(t, one, &got)
	if got.ID != "doc-1" {
		t.Fatalf("unexpected document: %+v", got)
	}

	list := serve(srv, http.MethodGet, "/v1/documents", "")
	if list.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200", list.Code)
	}
	var docs []docInfo
	decodeJSON(t, list, &docs)
	if !containsDoc(docs, "doc-1") {
		t.Fatalf("doc-1 missing from v1 listing: %+v", docs)
	}
}

// ---- session ----

// TestSessionPostLoopback covers POST /api/session succeeding without a PIN on
// loopback with a well-formed body.
func TestSessionPostLoopback(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/session", `{"pin":"anything"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		OK bool `json:"ok"`
	}
	decodeJSON(t, rec, &body)
	if !body.OK {
		t.Fatalf("session did not report ok: %s", rec.Body.String())
	}
}

// TestSessionPostInvalidJSON covers the 400 returned for a malformed body.
func TestSessionPostInvalidJSON(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/session", `{nope`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}
