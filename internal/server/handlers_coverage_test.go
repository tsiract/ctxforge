package server

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsiract/ctxforge/internal/registry"
)

// ---- shared helpers ----

// deadOllamaURL returns a URL that is guaranteed to refuse connections: a
// one-shot httptest server that is closed before any request reaches it.
func deadOllamaURL(t *testing.T) string {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := ts.URL
	ts.Close()
	return url
}

// multipartUpload posts a multipart body with a single file field plus any
// extra text fields, returning the recorder.
func multipartUpload(t *testing.T, srv *Server, target, filename, content string, fields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatalf("write field %s: %v", k, err)
		}
	}
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fw.Write([]byte(content)); err != nil {
		t.Fatalf("write form file: %v", err)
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

// directCall invokes one handler method with explicit path values, so tests can
// reach branches the router would otherwise normalize away.
func directCall(srv *Server, h http.HandlerFunc, method, target, body string, pathVals map[string]string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for k, v := range pathVals {
		req.SetPathValue(k, v)
	}
	h(rec, req)
	return rec
}

// jiraStub serves the two Jira endpoints the connector calls. A non-empty
// issueJSON is returned for the issue endpoint only when status is 200.
func jiraStub(t *testing.T, issueJSON string, status int) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/rest/api/3/myself"):
			w.WriteHeader(status)
		case strings.Contains(r.URL.Path, "/rest/api/3/issue/"):
			w.WriteHeader(status)
			if status == http.StatusOK && issueJSON != "" {
				_, _ = w.Write([]byte(issueJSON))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ts.Close)
	return ts
}

// confluenceStub serves the two Confluence endpoints the connector calls.
func confluenceStub(t *testing.T, pageJSON string, status int) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/wiki/rest/api/user/current"):
			w.WriteHeader(status)
		case strings.Contains(r.URL.Path, "/wiki/api/v2/pages/"):
			w.WriteHeader(status)
			if status == http.StatusOK && pageJSON != "" {
				_, _ = w.Write([]byte(pageJSON))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ts.Close)
	return ts
}

// configureJira stores a Jira integration pointing at the given base URL.
func configureJira(t *testing.T, srv *Server, baseURL, token string) {
	t.Helper()
	rec := serve(srv, http.MethodPost, "/api/integrations",
		fmt.Sprintf(`{"jira":{"baseUrl":%q,"email":"a@b.io","token":%q}}`, baseURL, token))
	if rec.Code != http.StatusOK {
		t.Fatalf("configure jira status = %d: %s", rec.Code, rec.Body.String())
	}
}

// configureConfluence stores a Confluence integration pointing at baseURL.
func configureConfluence(t *testing.T, srv *Server, baseURL, token string) {
	t.Helper()
	rec := serve(srv, http.MethodPost, "/api/integrations",
		fmt.Sprintf(`{"confluence":{"baseUrl":%q,"email":"a@b.io","token":%q}}`, baseURL, token))
	if rec.Code != http.StatusOK {
		t.Fatalf("configure confluence status = %d: %s", rec.Code, rec.Body.String())
	}
}

// eventStatusByID fetches the persisted status of one event id.
func eventStatusByID(t *testing.T, srv *Server, id string) string {
	t.Helper()
	rec := serve(srv, http.MethodGet, "/api/events", "")
	var body struct {
		Events []eventRow `json:"events"`
	}
	decodeJSON(t, rec, &body)
	for _, e := range body.Events {
		if e.ID == id {
			return e.Status
		}
	}
	return ""
}

// ---- Jira integration ----

const jiraIssueJSON = `{"fields":{"summary":"Fix login","description":"plain body text",` +
	`"issuetype":{"name":"Task"},"status":{"name":"Open"},"labels":["backend"]}}`

// TestJiraVerifySuccess covers handleJiraVerify succeeding against a stub that
// accepts the credentials.
func TestJiraVerifySuccess(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	configureJira(t, srv, jiraStub(t, "", http.StatusOK).URL, "tok")
	rec := serve(srv, http.MethodPost, "/api/integrations/jira/verify", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}

// TestJiraVerifyRejected covers handleJiraVerify returning 502 when the stub
// rejects the credentials.
func TestJiraVerifyRejected(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	configureJira(t, srv, jiraStub(t, "", http.StatusUnauthorized).URL, "tok")
	rec := serve(srv, http.MethodPost, "/api/integrations/jira/verify", "")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502: %s", rec.Code, rec.Body.String())
	}
}

// TestJiraImportSuccess covers the full import path: fetch an issue from the
// stub and index it through the embedding backend.
func TestJiraImportSuccess(t *testing.T) {
	srv := newEmbeddingServer(t)
	configureJira(t, srv, jiraStub(t, jiraIssueJSON, http.StatusOK).URL, "tok")
	rec := serve(srv, http.MethodPost, "/api/integrations/jira/import",
		`{"key":"PROJ-1","scope":{"id":"s1","roles":["team"]}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var info docInfo
	decodeJSON(t, rec, &info)
	if info.ID != "PROJ-1" || info.Type != "jira" || info.Chunks < 1 || info.Scope.ID != "s1" {
		t.Fatalf("unexpected imported document: %+v", info)
	}
}

// TestJiraImportUpstreamError covers the 502 returned when Jira answers with an
// error status.
func TestJiraImportUpstreamError(t *testing.T) {
	srv := newEmbeddingServer(t)
	configureJira(t, srv, jiraStub(t, "", http.StatusInternalServerError).URL, "tok")
	rec := serve(srv, http.MethodPost, "/api/integrations/jira/import", `{"key":"PROJ-1"}`)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502: %s", rec.Code, rec.Body.String())
	}
}

// TestJiraImportIndexError covers the 502 returned when the fetched issue can
// not be embedded.
func TestJiraImportIndexError(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	srv.pipeline.Ollama.BaseURL = deadOllamaURL(t)
	configureJira(t, srv, jiraStub(t, jiraIssueJSON, http.StatusOK).URL, "tok")
	rec := serve(srv, http.MethodPost, "/api/integrations/jira/import", `{"key":"PROJ-1"}`)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502: %s", rec.Code, rec.Body.String())
	}
}

// TestJiraImportBadJSON covers the 400 returned for a malformed body.
func TestJiraImportBadJSON(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/integrations/jira/import", `{oops`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// ---- Confluence integration ----

const confluencePageJSON = `{"title":"Onboarding","body":{"storage":{"value":"<p>Hello <b>world</b></p>"}}}`

// TestConfluenceVerifySuccess covers handleConfluenceVerify succeeding.
func TestConfluenceVerifySuccess(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	configureConfluence(t, srv, confluenceStub(t, "", http.StatusOK).URL, "tok")
	rec := serve(srv, http.MethodPost, "/api/integrations/confluence/verify", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}

// TestConfluenceVerifyRejected covers the 502 returned for rejected credentials.
func TestConfluenceVerifyRejected(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	configureConfluence(t, srv, confluenceStub(t, "", http.StatusForbidden).URL, "tok")
	rec := serve(srv, http.MethodPost, "/api/integrations/confluence/verify", "")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502: %s", rec.Code, rec.Body.String())
	}
}

// TestConfluenceImportSuccess covers the full Confluence import path.
func TestConfluenceImportSuccess(t *testing.T) {
	srv := newEmbeddingServer(t)
	configureConfluence(t, srv, confluenceStub(t, confluencePageJSON, http.StatusOK).URL, "tok")
	rec := serve(srv, http.MethodPost, "/api/integrations/confluence/import",
		`{"id":"12345","scope":{"id":"wiki","roles":[]}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var info docInfo
	decodeJSON(t, rec, &info)
	if info.ID != "12345" || info.Type != "confluence" || info.Chunks < 1 {
		t.Fatalf("unexpected imported page: %+v", info)
	}
}

// TestConfluenceImportUpstreamError covers the 502 for an upstream error.
func TestConfluenceImportUpstreamError(t *testing.T) {
	srv := newEmbeddingServer(t)
	configureConfluence(t, srv, confluenceStub(t, "", http.StatusNotFound).URL, "tok")
	rec := serve(srv, http.MethodPost, "/api/integrations/confluence/import", `{"id":"12345"}`)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502: %s", rec.Code, rec.Body.String())
	}
}

// TestConfluenceImportIndexError covers the 502 when embedding fails.
func TestConfluenceImportIndexError(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	srv.pipeline.Ollama.BaseURL = deadOllamaURL(t)
	configureConfluence(t, srv, confluenceStub(t, confluencePageJSON, http.StatusOK).URL, "tok")
	rec := serve(srv, http.MethodPost, "/api/integrations/confluence/import", `{"id":"12345"}`)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502: %s", rec.Code, rec.Body.String())
	}
}

// TestConfluenceImportBadJSON covers the 400 returned for a malformed body.
func TestConfluenceImportBadJSON(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/integrations/confluence/import", `{oops`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// ---- augmentWithKnowledge / runAgent ----

// TestAugmentWithKnowledge covers the retrieval-augmentation helper directly:
// the no-op case, the no-hits case, the hit case and the embedding error case.
func TestAugmentWithKnowledge(t *testing.T) {
	srv := newEmbeddingServer(t)
	emit := func(kind, data string) {}
	ctx := context.Background()

	// Both the query and the prompt are empty: nothing to do.
	empty := ""
	if err := srv.augmentWithKnowledge(ctx, &empty, analyzeRequest{}, emit); err != nil {
		t.Fatalf("empty augment error: %v", err)
	}

	// A query with no matching knowledge emits a log and leaves the prompt.
	noHits := "explain the project"
	if err := srv.augmentWithKnowledge(ctx, &noHits, analyzeRequest{Query: "nothing here"}, emit); err != nil {
		t.Fatalf("no-hits augment error: %v", err)
	}
	if strings.Contains(noHits, "Relevant context") {
		t.Fatalf("prompt should be unchanged with no hits: %q", noHits)
	}

	// Seed knowledge, then augment: the prompt is prefixed with the hits.
	if rec := serve(srv, http.MethodPost, "/api/knowledge/text",
		`{"id":"aug-1","content":"the quick brown fox jumps"}`); rec.Code != http.StatusOK {
		t.Fatalf("seed status = %d: %s", rec.Code, rec.Body.String())
	}
	prompt := "fox facts"
	if err := srv.augmentWithKnowledge(ctx, &prompt, analyzeRequest{Query: "fox"}, emit); err != nil {
		t.Fatalf("hit augment error: %v", err)
	}
	if !strings.Contains(prompt, "Relevant context") {
		t.Fatalf("prompt should carry retrieved context: %q", prompt)
	}

	// An unreachable embedding backend surfaces the error.
	dead := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	dead.pipeline.Ollama.BaseURL = deadOllamaURL(t)
	q := "hello"
	if err := dead.augmentWithKnowledge(ctx, &q, analyzeRequest{Query: "hello"}, emit); err == nil {
		t.Fatal("expected an embedding error from augmentWithKnowledge")
	}
}

// TestRunAgent covers the agent runner directly: an empty selection, an unknown
// target and a documented target whose CLI streams from PATH.
func TestRunAgent(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	var kinds []string
	emit := func(kind, data string) { kinds = append(kinds, kind) }

	// No target selected.
	srv.runAgent(context.Background(), "   ", "hi", emit)
	if !containsString(kinds, "error") {
		t.Fatalf("empty selection should emit an error: %v", kinds)
	}

	// A value that is not a documented target is refused.
	kinds = nil
	srv.runAgent(context.Background(), "definitely-not-a-real-exe-xyz", "hi", emit)
	if !containsString(kinds, "error") {
		t.Fatalf("unknown target should emit an error: %v", kinds)
	}

	// A documented target whose CLI is on PATH streams its output. Augment's
	// documented binary is `auggie`; the stub ignores the printed prompt.
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "auggie"), []byte("#!/bin/sh\necho hello agent\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	kinds = nil
	srv.runAgent(context.Background(), "augment", "hello agent", emit)
	if !containsString(kinds, "delta") || !containsString(kinds, "done") {
		t.Fatalf("augment should stream delta then done: %v", kinds)
	}
}

// ---- flushDueJobs ----

// TestFlushDueJobsDrainsQueue covers the queue runner draining a due event of a
// kind without an executor and one whose executor fails.
func TestFlushDueJobsDrainsQueue(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")

	// An unknown kind records a benign terminal result.
	post := serve(srv, http.MethodPost, "/api/events", `{"kind":"noop.kind","action":"a","subject":"s"}`)
	var noop eventRow
	decodeJSON(t, post, &noop)
	srv.flushDueJobs(context.Background())
	if got := eventStatusByID(t, srv, noop.ID); got != "done" {
		t.Fatalf("noop.kind status = %q, want done", got)
	}

	// prompt.submit without a configured chat model ends in error.
	post = serve(srv, http.MethodPost, "/api/events",
		`{"kind":"prompt.submit","action":"submit","subject":"claude","detail":"hi"}`)
	var prompt eventRow
	decodeJSON(t, post, &prompt)
	srv.flushDueJobs(context.Background())
	if got := eventStatusByID(t, srv, prompt.ID); got != "error" {
		t.Fatalf("prompt.submit status = %q, want error", got)
	}
}

// TestFlushDueJobsCancelled covers the early return when the parent context is
// already cancelled: the due event is left queued.
func TestFlushDueJobsCancelled(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	post := serve(srv, http.MethodPost, "/api/events", `{"kind":"noop.kind","action":"a"}`)
	var created eventRow
	decodeJSON(t, post, &created)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	srv.flushDueJobs(ctx)
	if got := eventStatusByID(t, srv, created.ID); got != "queued" {
		t.Fatalf("cancelled flush should leave event queued, got %q", got)
	}
}

// ---- logout / session ----

// TestLogoutRemovesSession covers handleLogout deleting a live session.
func TestLogoutRemovesSession(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "0.0.0.0:7717", "4321")
	rec := serve(srv, http.MethodPost, "/api/session", `{"pin":"4321"}`)
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("session did not set a cookie")
	}

	// The session works before logout.
	before := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/progress", nil)
	req.AddCookie(cookies[0])
	srv.Handler().ServeHTTP(before, req)
	if before.Code != http.StatusOK {
		t.Fatalf("session before logout = %d, want 200", before.Code)
	}

	// Logout with the cookie.
	out := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/session/logout", nil)
	req.AddCookie(cookies[0])
	srv.Handler().ServeHTTP(out, req)
	if out.Code != http.StatusOK {
		t.Fatalf("logout status = %d, want 200", out.Code)
	}

	// The session is gone.
	after := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/progress", nil)
	req.AddCookie(cookies[0])
	srv.Handler().ServeHTTP(after, req)
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("session after logout = %d, want 401", after.Code)
	}
}

// TestAuthenticatedExpiredSession covers the expired-session branch of the
// session check.
func TestAuthenticatedExpiredSession(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "0.0.0.0:7717", "4321")
	srv.sessions["expired-token"] = time.Now().Add(-time.Minute)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/progress", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "expired-token"})
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired session = %d, want 401", rec.Code)
	}
	if _, ok := srv.sessions["expired-token"]; ok {
		t.Fatal("expired session should be evicted")
	}
}

// TestPinMatchesNoPin covers the empty-PIN guard.
func TestPinMatchesNoPin(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	if srv.pinMatches("anything") {
		t.Fatal("a server without a PIN must never match")
	}
}

// ---- closed-store error paths ----

// TestClosedStoreErrors covers the 5xx branches that only fire when the
// underlying store fails: they exercise the error handling of many handlers.
func TestClosedStoreErrors(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	if err := srv.store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	cases := []struct {
		method, target, body string
	}{
		{http.MethodGet, "/api/events", ""},
		{http.MethodGet, "/api/prompt/history", ""},
		{http.MethodGet, "/api/knowledge/documents", ""},
		{http.MethodGet, "/v1/health", ""},
		{http.MethodGet, "/v1/documents", ""},
		{http.MethodGet, "/v1/documents/x", ""},
		{http.MethodGet, "/v1/tickets", ""},
		{http.MethodDelete, "/api/events", ""},
		{http.MethodDelete, "/api/events/x", ""},
		{http.MethodDelete, "/api/prompt/history/x", ""},
		{http.MethodDelete, "/api/knowledge/documents/x", ""},
		{http.MethodPost, "/api/settings", `{"chatModel":"llama3.1"}`},
		{http.MethodPost, "/api/integrations", `{"jira":{"baseUrl":"http://x","token":"t"}}`},
	}
	for _, c := range cases {
		rec := serve(srv, c.method, c.target, c.body)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("%s %s = %d, want 500: %s", c.method, c.target, rec.Code, rec.Body.String())
		}
	}

	// flushDueJobs must return quietly when the queue read fails.
	srv.flushDueJobs(context.Background())
}

// TestV1SearchStoreError covers the 500 returned when the search itself fails
// (the embedding backend is reachable, the store is not).
func TestV1SearchStoreError(t *testing.T) {
	srv := newEmbeddingServer(t)
	if err := srv.store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	rec := serve(srv, http.MethodPost, "/v1/search", `{"text":"anything"}`)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
}

// ---- facts / progress / models ----

// TestFactsBadRoot covers the 500 returned when the project root is invalid.
func TestFactsBadRoot(t *testing.T) {
	srv := newTestServer(t, filepath.Join(t.TempDir(), "missing-root"), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/facts", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
}

// TestProgressUnreadableDir covers the 500 returned when the reconstruction
// path exists but is not a directory.
func TestProgressUnreadableDir(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".ai-context"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".ai-context", "reconstruction"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := newTestServer(t, root, "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/progress", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
}

// TestModelsOllamaUnreachable covers the warning branch returned when Ollama
// cannot be reached.
func TestModelsOllamaUnreachable(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	srv.pipeline.Ollama.BaseURL = deadOllamaURL(t)
	rec := serve(srv, http.MethodGet, "/api/models", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Warning string `json:"warning"`
	}
	decodeJSON(t, rec, &body)
	if body.Warning == "" {
		t.Fatalf("expected a warning: %s", rec.Body.String())
	}
}

// ---- query / add text / upload ----

// TestQueryDefaultLimit covers handleQuery when no limit is supplied, and the
// embedding error path when the backend is unreachable.
func TestQueryDefaultLimit(t *testing.T) {
	srv := newEmbeddingServer(t)
	rec := serve(srv, http.MethodPost, "/api/knowledge/query", `{"text":"hello"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	dead := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	dead.pipeline.Ollama.BaseURL = deadOllamaURL(t)
	rec = serve(dead, http.MethodPost, "/api/knowledge/query", `{"text":"hello"}`)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("embed error status = %d, want 502: %s", rec.Code, rec.Body.String())
	}
}

// TestAddTextGeneratedID covers handleAddText assigning an id when none is
// given, and its embedding error path.
func TestAddTextGeneratedID(t *testing.T) {
	srv := newEmbeddingServer(t)
	rec := serve(srv, http.MethodPost, "/api/knowledge/text", `{"id":"","content":"auto id note"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var info docInfo
	decodeJSON(t, rec, &info)
	if info.ID == "" {
		t.Fatal("expected a generated document id")
	}

	dead := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	dead.pipeline.Ollama.BaseURL = deadOllamaURL(t)
	rec = serve(dead, http.MethodPost, "/api/knowledge/text", `{"id":"x","content":"hello"}`)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("embed error status = %d, want 502: %s", rec.Code, rec.Body.String())
	}
}

// TestUploadPDFAndImage covers the pdf and image branches of the upload handler.
// The pdf path shells out to pdftotext, which fails on the junk bytes; the
// image path uses the local image-to-text engine.
func TestUploadPDFAndImage(t *testing.T) {
	srv := newEmbeddingServer(t)

	pdf := multipartUpload(t, srv, "/api/knowledge/upload", "report.pdf", "not a real pdf", nil)
	if pdf.Code != http.StatusBadGateway && pdf.Code != http.StatusOK {
		t.Fatalf("pdf upload status = %d: %s", pdf.Code, pdf.Body.String())
	}

	img := multipartUpload(t, srv, "/api/knowledge/upload", "shot.png", "abc", nil)
	if img.Code != http.StatusBadGateway && img.Code != http.StatusOK {
		t.Fatalf("image upload status = %d: %s", img.Code, img.Body.String())
	}
}

// TestUploadImageVision covers the vision-OCR branch of the upload handler,
// which routes through the fake Ollama backend.
func TestUploadImageVision(t *testing.T) {
	srv := newEmbeddingServer(t)
	rec := multipartUpload(t, srv, "/api/knowledge/upload", "shot.png", "abc",
		map[string]string{"type": "image", "ocrEngine": "vision"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}

// ---- v1 index ----

// TestV1IndexEmbedError covers the 502 returned when indexing cannot embed.
func TestV1IndexEmbedError(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	srv.pipeline.Ollama.BaseURL = deadOllamaURL(t)
	rec := serve(srv, http.MethodPost, "/v1/index", `{"id":"a","type":"text","content":"hello"}`)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502: %s", rec.Code, rec.Body.String())
	}
}

// ---- analyze ----

// TestAnalyzeVariants covers the RAG-augmented, agent-engine, no-model and
// model-error branches of the analyze stream.
func TestAnalyzeVariants(t *testing.T) {
	srv := newEmbeddingServer(t)

	// RAG augmentation path (no hits on a fresh store).
	rag := serve(srv, http.MethodPost, "/api/analyze",
		`{"engine":"ollama","model":"llama3.1","prompt":"hi","useRag":true,"query":"hi"}`)
	if rag.Code != http.StatusOK || !strings.Contains(rag.Body.String(), `"type":"done"`) {
		t.Fatalf("rag analyze = %d %s", rag.Code, rag.Body.String())
	}

	// Agent engine path with a real executable.
	if _, err := exec.LookPath("echo"); err == nil {
		agent := serve(srv, http.MethodPost, "/api/analyze",
			`{"engine":"agent","model":"echo","prompt":"hi"}`)
		if agent.Code != http.StatusOK || !strings.Contains(agent.Body.String(), `"type":"done"`) {
			t.Fatalf("agent analyze = %d %s", agent.Code, agent.Body.String())
		}
	}

	// No chat model selected.
	none := serve(srv, http.MethodPost, "/api/analyze", `{"engine":"ollama","prompt":"hi"}`)
	if !strings.Contains(none.Body.String(), "no chat model selected") {
		t.Fatalf("expected no-model error frame: %s", none.Body.String())
	}

	// The generation itself fails.
	dead := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	dead.pipeline.Ollama.BaseURL = deadOllamaURL(t)
	errRec := serve(dead, http.MethodPost, "/api/analyze", `{"engine":"ollama","model":"m","prompt":"hi"}`)
	if !strings.Contains(errRec.Body.String(), `"type":"error"`) {
		t.Fatalf("expected an error frame: %s", errRec.Body.String())
	}
}

// ---- rewrite ----

// TestRewriteGetBadRoot covers the 500 returned when the project facts cannot
// be extracted.
func TestRewriteGetBadRoot(t *testing.T) {
	srv := newTestServer(t, filepath.Join(t.TempDir(), "missing-root"), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/rewrite", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
}

// TestRewriteBoardErrors covers the bad-target branches of the rewrite board
// handlers.
func TestRewriteBoardErrors(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")

	add := serve(srv, http.MethodPost, "/api/rewrite/cards", `{"target":"no-such-target"}`)
	if add.Code != http.StatusBadRequest {
		t.Fatalf("add bad target = %d, want 400: %s", add.Code, add.Body.String())
	}

	move := serve(srv, http.MethodPost, "/api/rewrite/cards/not-on-board/move", `{"column":"todo"}`)
	if move.Code != http.StatusBadRequest {
		t.Fatalf("move unknown target = %d, want 400: %s", move.Code, move.Body.String())
	}

	reopen := serve(srv, http.MethodPost, "/api/rewrite/cards/not-on-board/reopen", `{"comment":"problem"}`)
	if reopen.Code != http.StatusBadRequest {
		t.Fatalf("reopen unknown target = %d, want 400: %s", reopen.Code, reopen.Body.String())
	}

	ticket := serve(srv, http.MethodPost, "/api/rewrite/tickets", `{"title":"  "}`)
	if ticket.Code != http.StatusBadRequest {
		t.Fatalf("ticket with a blank title = %d, want 400: %s", ticket.Code, ticket.Body.String())
	}
}

// ---- questions ----

// TestQuestionGetSuccess covers reading a seeded question.
func TestQuestionGetSuccess(t *testing.T) {
	root := t.TempDir()
	srv := newTestServer(t, root, "127.0.0.1:7717", "")
	writeQuestionFile(t, root, "q-1", "wide")

	rec := serve(srv, http.MethodGet, "/api/questions/q-1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}

// TestQuestionAnswerNotFound covers the 400 returned when answering a question
// that does not exist.
func TestQuestionAnswerNotFound(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/questions/ghost/answer", `{"answer":"something"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestQuestionsListUnreadable covers the 500 returned when the questions path
// exists but is not a directory.
func TestQuestionsListUnreadable(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".ai-context"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".ai-context", "questions"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := newTestServer(t, root, "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/questions", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
}

// writeQuestionFile seeds a minimal question markdown file for the tests.
func writeQuestionFile(t *testing.T, root, id, title string) {
	t.Helper()
	dir := filepath.Join(root, ".ai-context", "questions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nid: " + id + "\nstatus: open\npriority: required\n---\n\n## Question\n" + title + "\n"
	if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// ---- skills ----

// TestSkillsListUnreadable covers the 500 returned when the tool's skills path
// exists but is not a directory.
func TestSkillsListUnreadable(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".claude", "skills"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := newTestServer(t, root, "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/skills", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
}

// TestSkillGetTooLarge covers the 413 returned for a skill file above the edit
// limit.
func TestSkillGetTooLarge(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".claude", "skills")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "big.md"), bytes.Repeat([]byte("a"), (2<<20)+1), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := newTestServer(t, root, "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/skills/big.md", "")
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413: %s", rec.Code, rec.Body.String())
	}
}

// TestSkillGetInvalidPath covers the 400 returned for a traversal path.
func TestSkillGetInvalidPath(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := directCall(srv, srv.handleSkillGet, http.MethodGet, "/api/skills/x", "", map[string]string{"path": ".."})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestSkillDeleteInvalidPath covers the 400 returned for a traversal path.
func TestSkillDeleteInvalidPath(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := directCall(srv, srv.handleSkillDelete, http.MethodDelete, "/api/skills/x", "", map[string]string{"path": ".."})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestSkillPutToolNotPresent covers the 400 returned when the selected tool's
// project directory does not exist.
func TestSkillPutToolNotPresent(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPut, "/api/skills/new.md?tool=cursor", `{"content":"x"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestSkillDeleteNonMarkdown covers the 400 returned for a non-.md path.
func TestSkillDeleteNonMarkdown(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodDelete, "/api/skills/notes.txt", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestSkillTreeSkipsHiddenAndSymlinks covers the dotfile and symlink skips.
func TestSkillTreeSkipsHiddenAndSymlinks(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".claude", "skills")
	if err := os.MkdirAll(filepath.Join(dir, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "real"), filepath.Join(dir, "link")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
	srv := newTestServer(t, root, "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/skills", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Tree []struct {
			Name string `json:"name"`
		} `json:"tree"`
	}
	decodeJSON(t, rec, &body)
	for _, n := range body.Tree {
		if n.Name == ".hidden" || n.Name == "link" {
			t.Fatalf("skill tree leaked hidden/symlink entry %q", n.Name)
		}
	}
}

// TestSkillsListExplicitTool covers resolveSkillTool honoring a known ?tool=.
func TestSkillsListExplicitTool(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/api/skills?tool=codex", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Tool string `json:"tool"`
	}
	decodeJSON(t, rec, &body)
	if body.Tool != "codex" {
		t.Fatalf("tool = %q, want codex", body.Tool)
	}
}

// ---- pure helpers ----

// TestSafeRelPathCases covers the path validator directly.
func TestSafeRelPathCases(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"a/b.md", true},
		{"skill.md", true},
		{"", false},
		{"/abs/path", false},
		{"a/../b", false},
		{"a//b", false},
		{"a\\b", false},
	}
	for _, c := range cases {
		if _, ok := safeRelPath(c.in); ok != c.want {
			t.Fatalf("safeRelPath(%q) ok = %v, want %v", c.in, ok, c.want)
		}
	}
}

// TestCapabilitySupportedCases covers the capability-note classifier.
func TestCapabilitySupportedCases(t *testing.T) {
	cases := map[string]bool{
		"":                        false,
		"supported via skills":    true,
		"not installed":           false,
		"requested, unverified":   false,
		"planned but implemented": true,
	}
	for detail, want := range cases {
		if got := capabilitySupported(detail); got != want {
			t.Fatalf("capabilitySupported(%q) = %v, want %v", detail, got, want)
		}
	}
}

// TestFeatureSnippetCases covers the per-tool command snippet branches.
func TestFeatureSnippetCases(t *testing.T) {
	claude, _ := registry.Find("claude")
	copilot, _ := registry.Find("copilot")
	codex, _ := registry.Find("codex")

	if got := featureSnippet(claude, "commands"); !strings.Contains(got, "slash commands") {
		t.Fatalf("claude commands snippet = %q", got)
	}
	if got := featureSnippet(copilot, "commands"); !strings.Contains(got, "prompt.md") {
		t.Fatalf("copilot commands snippet = %q", got)
	}
	if got := featureSnippet(codex, "commands"); !strings.Contains(got, "command palette") {
		t.Fatalf("default commands snippet = %q", got)
	}
	if got := featureSnippet(claude, "skills"); !strings.Contains(got, "ctxforge-analyze") {
		t.Fatalf("skills snippet = %q", got)
	}
	if got := featureSnippet(claude, "instructions"); !strings.Contains(got, "CLAUDE.md") {
		t.Fatalf("instructions snippet = %q", got)
	}
	if got := featureSnippet(claude, "agents"); got == "" {
		t.Fatal("agents snippet empty")
	}
	if got := featureSnippet(claude, "hooks"); got == "" {
		t.Fatal("hooks snippet empty")
	}
	if got := featureSnippet(claude, "unknown"); got != "" {
		t.Fatalf("unknown key snippet = %q, want empty", got)
	}
}

// TestDefaultPromptForKnownTool covers the generic per-tool lead sentence.
func TestDefaultPromptForKnownTool(t *testing.T) {
	got := defaultPromptFor("cursor")
	if !strings.HasPrefix(got, "You are working in this repository with ") {
		t.Fatalf("defaultPromptFor(cursor) = %q", got)
	}
}

// TestNewStoreOpenError covers the store-open error branch of New.
func TestNewStoreOpenError(t *testing.T) {
	dir := t.TempDir()
	if _, err := New(Config{Root: dir, Addr: "127.0.0.1:7717", StorePath: dir}); err == nil {
		t.Fatal("expected an error opening a directory as the database")
	}
}

// TestServeUIRoot covers serving the embedded SPA shell at the root path.
func TestServeUIRoot(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodGet, "/", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("root = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

// TestSettingsGetClosedStoreStaysOK documents that settings reads degrade to
// defaults rather than failing when the store is unavailable.
func TestSettingsGetClosedStoreStaysOK(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	_ = srv.store.Close()
	rec := serve(srv, http.MethodGet, "/api/settings", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("settings get = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}
