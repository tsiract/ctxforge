package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/questions"
)

func newTestServer(t *testing.T, root, addr, pin string) *Server {
	t.Helper()
	srv, err := New(Config{
		Root:      root,
		Addr:      addr,
		PIN:       pin,
		StorePath: filepath.Join(t.TempDir(), "ctxforge.db"),
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

func TestLoopbackIsOpen(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	if !srv.Local() {
		t.Fatal("loopback host should be treated as local")
	}
	h := srv.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/session", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("session status %d", rec.Code)
	}
	var session map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &session)
	if session["authenticated"] != true || session["needsPin"] != false {
		t.Fatalf("unexpected session: %v", session)
	}

	// A protected endpoint is reachable with no cookie on loopback.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/progress", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("protected endpoint status %d", rec.Code)
	}
}

func TestNetworkRequiresPin(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "0.0.0.0:7717", "4821")
	if srv.Local() {
		t.Fatal("non-loopback host should require a PIN")
	}
	h := srv.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/progress", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("protected endpoint without session = %d, want 401", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/session", strings.NewReader(`{"pin":"0000"}`)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong PIN = %d, want 401", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/session", strings.NewReader(`{"pin":"4821"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("correct PIN = %d, want 200", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("correct PIN did not set a session cookie")
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/progress", nil)
	req.AddCookie(cookies[0])
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("protected endpoint with session = %d, want 200", rec.Code)
	}
}

func TestSPAFallback(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	h := srv.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/knowledge", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("deep link should serve the SPA shell, got %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing-asset.js", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset = %d, want 404", rec.Code)
	}
}

func TestProgressCatalog(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".ai-context", "reconstruction")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "product-overview.md"), []byte("# Overview\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := newTestServer(t, root, "127.0.0.1:7717", "")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/progress", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("progress status %d", rec.Code)
	}
	var body struct {
		Total     int `json:"total"`
		Present   int `json:"present"`
		Documents []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"documents"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Total != len(reconstructionDocs) || len(body.Documents) != len(reconstructionDocs) {
		t.Fatalf("total=%d docs=%d want %d", body.Total, len(body.Documents), len(reconstructionDocs))
	}
	if body.Present != 1 {
		t.Fatalf("present = %d, want 1", body.Present)
	}
	for _, d := range body.Documents {
		if d.Name == "product-overview.md" && d.Status != "present" {
			t.Fatalf("product-overview should be present, got %q", d.Status)
		}
	}
}

// TestProgressCatalogFolderExpansion covers the expansion form: a catalog
// document may be present as a same-named folder holding one or more non-empty
// markdown files. The child paths are reported so the UI can show them.
func TestProgressCatalogFolderExpansion(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".ai-context", "reconstruction")
	folder := filepath.Join(dir, "product-overview")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "01-scope.md"), []byte("# Scope\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := newTestServer(t, root, "127.0.0.1:7717", "")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/progress", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("progress status %d", rec.Code)
	}
	var body struct {
		Present   int `json:"present"`
		Expanded  int `json:"expanded"`
		Documents []struct {
			Name     string   `json:"name"`
			Status   string   `json:"status"`
			Children []string `json:"children"`
		} `json:"documents"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Present != 1 {
		t.Fatalf("present = %d, want 1", body.Present)
	}
	if body.Expanded != 1 {
		t.Fatalf("expanded = %d, want 1", body.Expanded)
	}
	found := false
	for _, d := range body.Documents {
		if d.Name != "product-overview.md" {
			continue
		}
		found = true
		if d.Status != "present" {
			t.Fatalf("product-overview.md status = %q, want present", d.Status)
		}
		if len(d.Children) != 1 || d.Children[0] != "product-overview/01-scope.md" {
			t.Fatalf("children = %v, want [product-overview/01-scope.md]", d.Children)
		}
	}
	if !found {
		t.Fatal("product-overview.md missing from the catalog")
	}
}

func TestIsLoopback(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1": true,
		"localhost": true,
		"::1":       true,
		"0.0.0.0":   false,
		"10.0.0.5":  false,
		"example":   false,
	}
	for host, want := range cases {
		if got := IsLoopback(host); got != want {
			t.Errorf("IsLoopback(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestQuestionAnswerLifecycle(t *testing.T) {
	root := t.TempDir()
	srv := newTestServer(t, root, "127.0.0.1:7717", "")
	h := srv.Handler()

	// The analysis raises a question; the UI never authors one.
	if _, err := questions.Add(root, questions.Question{
		ID:       "q-auth",
		Question: "Which auth provider?",
		Why:      "It shapes the login flow.",
		Priority: "required",
	}); err != nil {
		t.Fatalf("seed question: %v", err)
	}

	// Authoring a question from the UI is deliberately not offered.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/questions", strings.NewReader(`{"question":"x"}`)))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("UI must not author questions, got %d", rec.Code)
	}

	// The list reports the one open question.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/questions", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list status %d", rec.Code)
	}
	var listed struct {
		Open      int `json:"open"`
		Questions []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"questions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if listed.Open != 1 || len(listed.Questions) != 1 || listed.Questions[0].ID != "q-auth" {
		t.Fatalf("unexpected list: %+v", listed)
	}

	// The user answers; the answer is recorded on disk for the agent to read.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/questions/q-auth/answer",
		strings.NewReader(`{"answer":"OIDC via Keycloak","respondent":"alice"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("answer status %d: %s", rec.Code, rec.Body.String())
	}
	var answered struct {
		Status string `json:"status"`
		Answer string `json:"answer"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &answered); err != nil {
		t.Fatal(err)
	}
	if answered.Status != "answered" || answered.Answer != "OIDC via Keycloak" {
		t.Fatalf("unexpected answer: %+v", answered)
	}
	if stored, err := questions.Get(root, "q-auth"); err != nil || stored.Answer != "OIDC via Keycloak" {
		t.Fatalf("answer not persisted: %+v %v", stored, err)
	}

	// An empty answer is rejected and an unknown question is not found.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/questions/q-auth/answer", strings.NewReader(`{"answer":"   "}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty answer = %d, want 400", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/questions/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown question = %d, want 404", rec.Code)
	}
}

func TestSkillManagement(t *testing.T) {
	root := t.TempDir()
	// The project uses Claude Code and already ships a skill of its own.
	projSkill := filepath.Join(root, ".claude", "skills", "my-skill", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(projSkill), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(projSkill, []byte("# my skill\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := newTestServer(t, root, "127.0.0.1:7717", "")
	h := srv.Handler()

	// The editor browses the project's real tool directory and shows every skill.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/skills", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list skills status %d", rec.Code)
	}
	var list struct {
		Tool      string `json:"tool"`
		Directory string `json:"directory"`
		Present   bool   `json:"present"`
		Tree      []struct {
			Name     string `json:"name"`
			Dir      bool   `json:"dir"`
			Children []struct {
				Name string `json:"name"`
			} `json:"children"`
		} `json:"tree"`
		Tools []struct {
			ID      string `json:"id"`
			Present bool   `json:"present"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if list.Tool != "claude" || list.Directory != ".claude/skills" || !list.Present {
		t.Fatalf("unexpected tool view: %+v", list)
	}
	if len(list.Tree) != 1 || list.Tree[0].Name != "my-skill" || !list.Tree[0].Dir {
		t.Fatalf("expected my-skill folder in tree: %+v", list.Tree)
	}

	// Reading returns the project's own skill content.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/skills/my-skill/SKILL.md", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "my skill") {
		t.Fatalf("read skill = %d %s", rec.Code, rec.Body.String())
	}

	// Writing edits the file in place inside the tool directory.
	edit := `{"content":"# edited\n"}`
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/skills/my-skill/SKILL.md", strings.NewReader(edit)))
	if rec.Code != http.StatusOK {
		t.Fatalf("save skill status %d: %s", rec.Code, rec.Body.String())
	}
	if data, _ := os.ReadFile(projSkill); !strings.Contains(string(data), "edited") {
		t.Fatalf("edit not written to the tool dir: %q", string(data))
	}

	// Deleting removes it and non-markdown paths are rejected.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/skills/my-skill/SKILL.md", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("delete skill status %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/skills/my-skill/notes.txt", strings.NewReader(edit)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("non-markdown path = %d, want 400", rec.Code)
	}
}

// TestSetupEndpoints covers the dashboard banner's initialization path: the UI
// reports a fresh project as not initialized, runs the same preparation
// `ctxforge init` runs, and then reports it initialized. An unknown tool is
// refused before anything is written.
func TestSetupEndpoints(t *testing.T) {
	root := t.TempDir()
	srv := newTestServer(t, root, "127.0.0.1:7717", "")
	h := srv.Handler()

	// A fresh project has not been initialized.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/setup", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("setup status %d", rec.Code)
	}
	var status struct {
		Initialized bool   `json:"initialized"`
		Agent       string `json:"agent"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.Initialized {
		t.Fatalf("fresh project should be uninitialized: %+v", status)
	}

	// An unknown tool is refused before anything is written.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/setup", strings.NewReader(`{"agent":"nope"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown tool = %d, want 400", rec.Code)
	}

	// Initialize for a known tool: the server drives the same internal/setup the
	// CLI uses, so the project ends up identical.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/setup", strings.NewReader(`{"agent":"claude"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("initialize status %d: %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if !status.Initialized || status.Agent != "claude" {
		t.Fatalf("unexpected setup result: %+v", status)
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "skills", "ctxforge-analyze", "SKILL.md")); err != nil {
		t.Fatalf("skill not installed: %v", err)
	}

	// The status now reflects the persisted record.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/setup", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if !status.Initialized || status.Agent != "claude" {
		t.Fatalf("setup not persisted: %+v", status)
	}
}

// TestLogoutClearsSessionCookie is a regression test for the cookie hardening:
// logout must expire the session cookie, and the cookie must stay HttpOnly and
// SameSite=Strict so a script cannot read it nor a cross-site request send it.
func TestLogoutClearsSessionCookie(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/session/logout", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("logout status %d", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("want exactly one clearing cookie, got %d", len(cookies))
	}
	c := cookies[0]
	if c.Name != sessionCookie || c.Value != "" || c.MaxAge >= 0 {
		t.Fatalf("cookie not cleared: %+v", c)
	}
	if !c.HttpOnly {
		t.Fatal("session cookie must be HttpOnly")
	}
	if c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie SameSite = %v, want Strict", c.SameSite)
	}
}

// TestMethodMismatchIs405 covers the ServeMux method+path routing: a path that
// exists with a different method is a 405, never a silent fall-through to the
// SPA shell.
func TestMethodMismatchIs405(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(`{}`)))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("PUT /api/settings = %d, want 405", rec.Code)
	}
}

// newKeyedTestServer builds a loopback server whose machine API (and therefore
// /mcp, which shares the key) requires the given bearer key.
func newKeyedTestServer(t *testing.T, key string) *Server {
	t.Helper()
	srv, err := New(Config{
		Root:      t.TempDir(),
		Addr:      "127.0.0.1:7717",
		APIKey:    key,
		StorePath: filepath.Join(t.TempDir(), "ctxforge.db"),
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

func postMCP(t *testing.T, srv *Server, body, key string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

// TestMCPHTTPInitialize proves `ctxforge serve` answers MCP over the Streamable
// HTTP transport at POST /mcp from the same process as the UI and /v1.
func TestMCPHTTPInitialize(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := postMCP(t, srv, `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("initialize status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("content type = %q, want application/json", ct)
	}
	var resp struct {
		Result struct {
			ServerInfo map[string]any `json:"serverInfo"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Result.ServerInfo["name"] != "ctxforge" {
		t.Fatalf("serverInfo = %v, want name ctxforge", resp.Result.ServerInfo)
	}
}

// TestMCPHTTPToolsList checks the tool surface is reachable over HTTP, i.e. the
// HTTP transport reuses the same dispatcher as stdio.
func TestMCPHTTPToolsList(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := postMCP(t, srv, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, "")
	var resp struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	found := false
	for _, tool := range resp.Result.Tools {
		if tool.Name == "search_context" {
			found = true
		}
	}
	if !found {
		t.Fatalf("search_context missing from tools/list: %+v", resp.Result.Tools)
	}
}

// TestMCPHTTPNotificationAccepted: a request without an id is a notification, so
// it is applied and answered with 202 and no body, per the MCP HTTP transport.
func TestMCPHTTPNotificationAccepted(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := postMCP(t, srv, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, "")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("notification status = %d, want 202", rec.Code)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != "" {
		t.Fatalf("notification body = %q, want empty", body)
	}
}

// TestMCPHTTPParseError: malformed JSON is reported as a JSON-RPC parse error
// with HTTP 200, so a client can always read a JSON-RPC reply.
func TestMCPHTTPParseError(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := postMCP(t, srv, `{not json`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("parse-error status = %d, want 200", rec.Code)
	}
	var resp struct {
		Error *struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Error == nil || resp.Error.Code != -32700 {
		t.Fatalf("error = %+v, want -32700", resp.Error)
	}
}

// TestMCPHTTPRequiresBearer: /mcp shares the machine API's bearer key, so a
// server configured with a key rejects an unauthenticated MCP call.
func TestMCPHTTPRequiresBearer(t *testing.T) {
	srv := newKeyedTestServer(t, "secret")
	if rec := postMCP(t, srv, `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing key status = %d, want 401", rec.Code)
	}
	if rec := postMCP(t, srv, `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, "secret"); rec.Code != http.StatusOK {
		t.Fatalf("valid key status = %d, want 200", rec.Code)
	}
}
