package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// ---- upload ----

// multipartForm builds a multipart/form-data request body with a single,
// optional file field and returns the recorder for one request against srv.
func multipartForm(t *testing.T, srv *Server, target, field, filename, content string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if field != "" {
		fw, err := mw.CreateFormFile(field, filename)
		if err != nil {
			t.Fatalf("create form file: %v", err)
		}
		if _, err := fw.Write([]byte(content)); err != nil {
			t.Fatalf("write form file: %v", err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, target, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

// TestUploadSuccess covers POST /api/knowledge/upload indexing a small text file
// through the fake embedding backend.
func TestUploadSuccess(t *testing.T) {
	srv := newEmbeddingServer(t)
	rec := multipartForm(t, srv, "/api/knowledge/upload", "file", "note.txt", "hello from an upload")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Document docInfo `json:"document"`
	}
	decodeJSON(t, rec, &body)
	if body.Document.ID == "" || body.Document.Type != "text" {
		t.Fatalf("unexpected upload document: %+v", body.Document)
	}
}

// TestUploadMissingFileField covers the 400 returned when the form has no file.
func TestUploadMissingFileField(t *testing.T) {
	srv := newEmbeddingServer(t)
	rec := multipartForm(t, srv, "/api/knowledge/upload", "", "", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestUploadMalformed covers the 400 returned for a body that is not multipart.
func TestUploadMalformed(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/knowledge/upload", "not a multipart body")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// ---- integration verify/import ----

// TestJiraVerifyUnreachable covers the 502 returned when no real Jira server is
// configured.
func TestJiraVerifyUnreachable(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/integrations/jira/verify", "")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502: %s", rec.Code, rec.Body.String())
	}
}

// TestJiraImportEmptyKey covers the 400 returned for a missing issue key.
func TestJiraImportEmptyKey(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/integrations/jira/import", `{"key":"  "}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestConfluenceVerifyUnreachable covers the 502 returned when no real
// Confluence server is configured.
func TestConfluenceVerifyUnreachable(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/integrations/confluence/verify", "")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502: %s", rec.Code, rec.Body.String())
	}
}

// TestConfluenceImportEmptyID covers the 400 returned for a missing page id.
func TestConfluenceImportEmptyID(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/integrations/confluence/import", `{"id":""}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// ---- models ----

// modelStubServer answers Ollama's /api/tags with one embedding, one chat and
// one vision model so the classification can be asserted.
func modelStubServer(t *testing.T) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/api/tags") {
			_ = json.NewEncoder(w).Encode(map[string]any{"models": []map[string]string{
				{"name": "llava"},
				{"name": "nomic-embed-text"},
				{"name": "llama3.1"},
			}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"response": "ok", "done": true})
	}))
	t.Cleanup(ts.Close)
	return ts
}

// TestModelsClassifyVision covers GET /api/models bucketing a vision model
// (llava) into the vision array, an embed model into embedding and the rest
// into chat.
func TestModelsClassifyVision(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	srv.pipeline.Ollama.BaseURL = modelStubServer(t).URL
	rec := serve(srv, http.MethodGet, "/api/models", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Embedding []string `json:"embedding"`
		Chat      []string `json:"chat"`
		Vision    []string `json:"vision"`
	}
	decodeJSON(t, rec, &body)
	if !containsString(body.Vision, "llava") {
		t.Fatalf("llava missing from vision bucket: %+v", body.Vision)
	}
	if !containsString(body.Embedding, "nomic-embed-text") {
		t.Fatalf("embedding model missing: %+v", body.Embedding)
	}
	if !containsString(body.Chat, "llama3.1") {
		t.Fatalf("chat model missing: %+v", body.Chat)
	}
}

// containsString reports whether value is present in the slice.
func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

// ---- analyze ----

// TestAnalyzeInvalidJSON covers the 400 returned for a malformed body.
func TestAnalyzeInvalidJSON(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/analyze", `{not-json`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// ---- events ----

// TestEventSendNotFound covers the 404 returned when the event id does not exist.
func TestEventSendNotFound(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/events/does-not-exist/send", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", rec.Code, rec.Body.String())
	}
}

// TestEventSendNotQueued covers the 400 returned when the event has already run.
func TestEventSendNotQueued(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	post := serve(srv, http.MethodPost, "/api/events",
		`{"kind":"custom.kind","action":"do","subject":"s","detail":"d","delaySeconds":3600}`)
	var created eventRow
	decodeJSON(t, post, &created)

	first := serve(srv, http.MethodPost, "/api/events/"+created.ID+"/send", "")
	if first.Code != http.StatusOK {
		t.Fatalf("first send status = %d, want 200: %s", first.Code, first.Body.String())
	}
	second := serve(srv, http.MethodPost, "/api/events/"+created.ID+"/send", "")
	if second.Code != http.StatusBadRequest {
		t.Fatalf("second send status = %d, want 400: %s", second.Code, second.Body.String())
	}
}

// ---- questions ----

// TestQuestionsList covers GET /api/questions returning the envelope with a
// questions array.
func TestQuestionsList(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/questions", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Questions []json.RawMessage `json:"questions"`
		Dir       string            `json:"dir"`
	}
	decodeJSON(t, rec, &body)
	if body.Questions == nil {
		t.Fatalf("questions array missing: %s", rec.Body.String())
	}
	if body.Dir == "" {
		t.Fatalf("dir missing: %s", rec.Body.String())
	}
}

// TestQuestionGetNotFound covers the 404 returned for an unknown question id.
func TestQuestionGetNotFound(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/questions/missing", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", rec.Code, rec.Body.String())
	}
}

// TestQuestionAnswerEmpty covers the 400 returned for a blank answer.
func TestQuestionAnswerEmpty(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/questions/q1/answer", `{"answer":"   "}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestQuestionAnswerInvalidJSON covers the 400 returned for a malformed body.
func TestQuestionAnswerInvalidJSON(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/questions/q1/answer", `{nope`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// ---- skills ----

// TestSkillsList covers GET /api/skills returning the tree and tool catalog.
func TestSkillsList(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/skills", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Tool  string            `json:"tool"`
		Tree  []json.RawMessage `json:"tree"`
		Tools []json.RawMessage `json:"tools"`
	}
	decodeJSON(t, rec, &body)
	if body.Tool == "" || len(body.Tools) == 0 {
		t.Fatalf("unexpected skills view: %s", rec.Body.String())
	}
}

// TestSkillGetNotFound covers the 404 returned for a missing skill file.
func TestSkillGetNotFound(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/skills/does-not-exist.md", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", rec.Code, rec.Body.String())
	}
}

// TestSkillPutInvalidJSON covers the 400 returned for a malformed body.
func TestSkillPutInvalidJSON(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPut, "/api/skills/new.md", `{oops`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestSkillPutNonMarkdown covers the 400 returned for a non-.md path.
func TestSkillPutNonMarkdown(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPut, "/api/skills/note.txt", `{"content":"x"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestSkillDelete covers DELETE /api/skills/{path} succeeding even when the file
// is already gone.
func TestSkillDelete(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodDelete, "/api/skills/gone.md", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var ok struct {
		OK bool `json:"ok"`
	}
	decodeJSON(t, rec, &ok)
	if !ok.OK {
		t.Fatalf("delete did not report ok: %s", rec.Body.String())
	}
}

// ---- v1 ----

// TestV1Describe covers GET /v1 returning the machine-readable API description
// including its content_types.
func TestV1Describe(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/v1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Name         string            `json:"name"`
		ContentTypes map[string]string `json:"content_types"`
	}
	decodeJSON(t, rec, &body)
	if body.Name == "" || len(body.ContentTypes) == 0 {
		t.Fatalf("unexpected describe body: %s", rec.Body.String())
	}
}

// TestV1DocumentNotFound covers the 404 returned for an unknown document id.
func TestV1DocumentNotFound(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/v1/documents/missing", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", rec.Code, rec.Body.String())
	}
}

// TestV1TicketsGroups covers GET /v1/tickets always exposing the four hierarchy
// buckets, even on an empty store.
func TestV1TicketsGroups(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/v1/tickets", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Tickets []json.RawMessage            `json:"tickets"`
		Groups  map[string][]json.RawMessage `json:"groups"`
	}
	decodeJSON(t, rec, &body)
	for _, key := range []string{"epic", "parent", "subtask", "task"} {
		if _, ok := body.Groups[key]; !ok {
			t.Fatalf("ticket groups missing %q: %s", key, rec.Body.String())
		}
	}
}

// TestV1SearchInvalidJSON covers the 400 returned for a malformed body.
func TestV1SearchInvalidJSON(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/v1/search", `{oops`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// ---- prompt ----

// TestPromptGetUnknownToolFallsBack covers GET /api/prompt falling back to the
// Claude template when the tool is unknown.
func TestPromptGetUnknownToolFallsBack(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/prompt?tool=nonexistent", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Tool string `json:"tool"`
	}
	decodeJSON(t, rec, &body)
	if body.Tool != "claude" {
		t.Fatalf("tool = %q, want claude fallback", body.Tool)
	}
}

// TestPromptPostInvalidJSON covers the 400 returned for a malformed body.
func TestPromptPostInvalidJSON(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/prompt", `{oops`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestPromptHistoryEmpty covers GET /api/prompt/history returning a history
// array on a fresh store.
func TestPromptHistoryEmpty(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/prompt/history", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		History []eventRow `json:"history"`
	}
	decodeJSON(t, rec, &body)
	if body.History == nil {
		t.Fatalf("history array missing: %s", rec.Body.String())
	}
}

// ---- helpers ----

// TestSanitizeID covers the id normalization used before filesystem use.
func TestSanitizeID(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"  Hello World  ", "Hello World"},
		{"a/b/c.txt", "c.txt"},
		{"we!rd@name", "we_rd_name"},
		{"file name.pdf", "file name.pdf"},
		{"", ""},
		{"   ", ""},
	}
	for _, c := range cases {
		if got := sanitizeID(c.in); got != c.want {
			t.Fatalf("sanitizeID(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestDetectType covers extension-to-document-type mapping.
func TestDetectType(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"report.pdf", "pdf"},
		{"shot.PNG", "image"},
		{"photo.jpeg", "image"},
		{"notes.txt", "text"},
		{"README", "text"},
	}
	for _, c := range cases {
		if got := detectType(c.in); got != c.want {
			t.Fatalf("detectType(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestEngineLabel covers the OCR engine normalization for audit detail.
func TestEngineLabel(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"vision", "vision"},
		{"plain", "plain"},
		{"ollama", "plain"},
		{"", "plain"},
	}
	for _, c := range cases {
		if got := engineLabel(c.in); got != c.want {
			t.Fatalf("engineLabel(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestBoolLabel covers the on/off label used in audit details.
func TestBoolLabel(t *testing.T) {
	if got := boolLabel(true); got != "on" {
		t.Fatalf("boolLabel(true) = %q, want on", got)
	}
	if got := boolLabel(false); got != "off" {
		t.Fatalf("boolLabel(false) = %q, want off", got)
	}
}

// TestIsVisionModel covers the vision-model marker classification.
func TestIsVisionModel(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"llava", true},
		{"bakllava:latest", true},
		{"minicpm-v", true},
		{"llama3.1", false},
		{"nomic-embed-text", false},
	}
	for _, c := range cases {
		if got := isVisionModel(c.in); got != c.want {
			t.Fatalf("isVisionModel(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

// TestTruncate covers the query-detail truncation helper.
func TestTruncate(t *testing.T) {
	if got := truncate("hello", 10); got != "hello" {
		t.Fatalf("truncate short = %q, want unchanged", got)
	}
	if got := truncate("hello world", 5); got != "hello" {
		t.Fatalf("truncate long = %q, want the first 5 bytes", got)
	}
	if got := truncate("abc", 3); got != "abc" {
		t.Fatalf("truncate exact = %q, want unchanged", got)
	}
}

// TestDefaultPromptFor covers the per-tool lead sentences of the default
// template and its shared body.
func TestDefaultPromptFor(t *testing.T) {
	cases := []struct {
		tool, lead string
	}{
		{"claude", "You are Claude Code"},
		{"codex", "You are OpenAI Codex"},
		{"copilot", "You are GitHub Copilot"},
		{"gemini", "You are Gemini CLI"},
	}
	for _, c := range cases {
		got := defaultPromptFor(c.tool)
		if !strings.HasPrefix(got, c.lead) {
			t.Fatalf("defaultPromptFor(%q) = %q, want prefix %q", c.tool, got, c.lead)
		}
		if !strings.Contains(got, "{{tools}}") || !strings.Contains(got, "ctxforge-analyze") {
			t.Fatalf("defaultPromptFor(%q) missing shared body: %q", c.tool, got)
		}
	}
	if got := defaultPromptFor("unknown-tool"); !strings.HasPrefix(got, "You are an AI coding assistant") {
		t.Fatalf("defaultPromptFor(unknown) = %q, want generic lead", got)
	}
}

// ---- rewrite ----

// TestRewriteAddInvalidJSON covers the 400 returned for a malformed card body.
func TestRewriteAddInvalidJSON(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/rewrite/cards", `{oops`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestRewriteMoveInvalidJSON covers the 400 returned for a malformed move body.
func TestRewriteMoveInvalidJSON(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/rewrite/cards/target/move", `{oops`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestRewriteHandoffInvalidJSON covers the 400 returned for a malformed handoff
// body.
func TestRewriteHandoffInvalidJSON(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/rewrite/cards/target/handoff", `{oops`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestRewriteStateInvalidJSON covers the 400 returned for a malformed state body.
func TestRewriteStateInvalidJSON(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/rewrite/cards/target/state", `{oops`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestRewriteRemove covers DELETE /api/rewrite/cards/{target}; an unknown target
// is reported as a client error, never a server error.
func TestRewriteRemove(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodDelete, "/api/rewrite/cards/nonexistent", "")
	if rec.Code != http.StatusOK && rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 200 or 400: %s", rec.Code, rec.Body.String())
	}
}
