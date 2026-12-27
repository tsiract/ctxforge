package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tsiract/ctxforge/internal/agent"
	"github.com/tsiract/ctxforge/internal/githistory"
)

// stubOllama returns an httptest server that answers the two endpoints the RAG
// pipeline needs, so no real Ollama is required.
func stubOllama(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/embeddings":
			_ = json.NewEncoder(w).Encode(map[string]any{"embedding": []float32{1, 0, 0}})
		case "/api/generate":
			_ = json.NewEncoder(w).Encode(map[string]any{"response": "vision text", "done": true})
		default:
			http.NotFound(w, r)
		}
	}))
}

// freePort returns a port that was momentarily free on the loopback interface.
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// ---- serve ------------------------------------------------------------------

func TestServeUsageAndLoopbackValidation(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer

	// --help exits 0 without binding.
	if code := Run([]string{"serve", "--help", root}, &out, &errout); code != 0 {
		t.Fatalf("serve --help should be 0, got %d", code)
	}

	// More than one positional directory is a usage error.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"serve", "a", "b"}, &out, &errout); code != 2 {
		t.Fatalf("serve with two dirs should be 2, got %d", code)
	}

	// A non-loopback host without a PIN is refused. The PIN is not a flag; with
	// non-interactive stdin there is nothing to prompt, so it must come from
	// CTXFORGE_PIN (ctxforge.env).
	out.Reset()
	errout.Reset()
	if code := Run([]string{"serve", "--host", "0.0.0.0", root}, &out, &errout); code != 2 {
		t.Fatalf("non-loopback without a PIN should be 2, got %d %s", code, errout.String())
	}
	if !strings.Contains(errout.String(), "CTXFORGE_PIN") {
		t.Fatalf("expected a CTXFORGE_PIN hint: %s", errout.String())
	}

	// A non-loopback host with a PIN but no API key is refused.
	t.Setenv("CTXFORGE_PIN", "p")
	out.Reset()
	errout.Reset()
	if code := Run([]string{"serve", "--host", "0.0.0.0", root}, &out, &errout); code != 2 {
		t.Fatalf("non-loopback without an API key should be 2, got %d %s", code, errout.String())
	}
	if !strings.Contains(errout.String(), "--key") {
		t.Fatalf("expected a --key hint: %s", errout.String())
	}

	// A non-loopback hostname (not an IP) is likewise refused.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"serve", "--host", "example.com", root}, &out, &errout); code != 2 {
		t.Fatalf("non-loopback hostname should be 2, got %d", code)
	}
}

func TestServeStartsLoopbackAndServesUI(t *testing.T) {
	root := t.TempDir()
	port := freePort(t)
	storePath := filepath.Join(root, "serve.db")
	var out, errout bytes.Buffer

	// serve blocks in ListenAndServe; run it in the background and poll the port.
	go func() {
		Run([]string{"serve", "--port", strconv.Itoa(port), "--store", storePath, root}, &out, &errout)
	}()

	base := fmt.Sprintf("http://127.0.0.1:%d/", port)
	deadline := time.Now().Add(10 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		resp, err := http.Get(base) //nolint:gosec // loopback test server
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode >= 500 {
				t.Fatalf("serve UI returned status %d", resp.StatusCode)
			}
			return
		}
		lastErr = err
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("server never became reachable: %v (stderr: %s)", lastErr, errout.String())
}

// ---- mcp --------------------------------------------------------------------

func TestMCPStdioExchange(t *testing.T) {
	root := t.TempDir()
	storePath := filepath.Join(root, "mcp.db")
	in := strings.NewReader(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"does/not/exist"}`,
	}, "\n") + "\n")
	var out, errout bytes.Buffer
	if code := RunWithInput([]string{"mcp", "--store", storePath, root}, in, &out, &errout); code != 0 {
		t.Fatalf("mcp: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "protocolVersion") || !strings.Contains(out.String(), "tools") {
		t.Fatalf("unexpected mcp output: %s", out.String())
	}
}

func TestMCPUsageAndStoreError(t *testing.T) {
	var out, errout bytes.Buffer
	// Two positional directories is a usage error.
	if code := Run([]string{"mcp", "a", "b"}, &out, &errout); code != 2 {
		t.Fatalf("mcp with two dirs should be 2, got %d", code)
	}
	out.Reset()
	errout.Reset()
	// A store path that is a directory cannot be opened.
	dir := t.TempDir()
	if code := RunWithInput([]string{"mcp", "--store", dir, dir}, strings.NewReader(""), &out, &errout); code != 1 {
		t.Fatalf("mcp with a directory store should be 1, got %d %s", code, errout.String())
	}
}

// ---- RAG --------------------------------------------------------------------

func TestRAGQueryWithStub(t *testing.T) {
	srv := stubOllama(t)
	defer srv.Close()
	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{
		"rag", "query", "--text", "hello", "--roles", "admin,reader",
		"--store", filepath.Join(root, "q.db"), "--ollama", srv.URL,
	}, &out, &errout); code != 0 {
		t.Fatalf("rag query: %d %s", code, errout.String())
	}
	if !json.Valid(out.Bytes()) && strings.TrimSpace(out.String()) != "null" {
		t.Fatalf("rag query output is not JSON: %s", out.String())
	}
}

func TestRAGQueryEmbedErrorDegradesToLexical(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()
	var out, errout bytes.Buffer
	if code := Run([]string{
		"rag", "query", "--text", "hi",
		"--store", filepath.Join(t.TempDir(), "q.db"), "--ollama", bad.URL,
	}, &out, &errout); code != 0 {
		t.Fatalf("rag query with a failing embedder should degrade to 0, got %d %s", code, errout.String())
	}
	// The degradation must be announced, never silent.
	if !strings.Contains(errout.String(), "lexical") {
		t.Fatalf("expected a lexical-fallback note, got %q", errout.String())
	}
}

func TestRAGQueryUsageLimit(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"rag", "query", "--text", "x", "--limit", "0"}, &out, &errout); code != 2 {
		t.Fatalf("rag query --limit 0 should be 2, got %d", code)
	}
}

func TestRAGQueryStoreError(t *testing.T) {
	var out, errout bytes.Buffer
	// The store path is an existing directory, which cannot be opened as SQLite.
	if code := Run([]string{"rag", "query", "--text", "x", "--store", t.TempDir()}, &out, &errout); code != 1 {
		t.Fatalf("rag query with a directory store should be 1, got %d %s", code, errout.String())
	}
}

func TestRAGJiraWithStub(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/rest/api/3/issue/PROJ-1") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"fields": map[string]any{
				"summary":     "Fix the thing",
				"description": "line one",
				"issuetype":   map[string]any{"name": "Story"},
				"status":      map[string]any{"name": "In Progress"},
				"labels":      []string{"backend"},
			},
		})
	}))
	defer api.Close()
	ollama := stubOllama(t)
	defer ollama.Close()

	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{
		"rag", "jira", "--key", "PROJ-1", "--base-url", api.URL, "--email", "me@example.com",
		"--token", "tok", "--store", filepath.Join(root, "j.db"), "--ollama", ollama.URL,
	}, &out, &errout); code != 0 {
		t.Fatalf("rag jira: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "Indexed Jira issue") {
		t.Fatalf("unexpected output: %s", out.String())
	}
}

func TestRAGJiraFetchError(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer api.Close()
	var out, errout bytes.Buffer
	if code := Run([]string{
		"rag", "jira", "--key", "PROJ-404", "--base-url", api.URL, "--token", "tok",
		"--store", filepath.Join(t.TempDir(), "j.db"),
	}, &out, &errout); code != 1 {
		t.Fatalf("rag jira with a missing issue should be 1, got %d %s", code, errout.String())
	}
}

func TestRAGConfluenceWithStub(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/wiki/api/v2/pages/123") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"title": "My Page",
			"body":  map[string]any{"storage": map[string]any{"value": "<p>Hello <b>world</b></p>"}},
		})
	}))
	defer api.Close()
	ollama := stubOllama(t)
	defer ollama.Close()

	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{
		"rag", "confluence", "--id", "123", "--base-url", api.URL, "--email", "me@example.com",
		"--token", "tok", "--store", filepath.Join(root, "c.db"), "--ollama", ollama.URL,
	}, &out, &errout); code != 0 {
		t.Fatalf("rag confluence: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "Indexed Confluence page") {
		t.Fatalf("unexpected output: %s", out.String())
	}
}

func TestRAGConfluenceFetchError(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer api.Close()
	var out, errout bytes.Buffer
	if code := Run([]string{
		"rag", "confluence", "--id", "404", "--base-url", api.URL, "--token", "tok",
		"--store", filepath.Join(t.TempDir(), "c.db"),
	}, &out, &errout); code != 1 {
		t.Fatalf("rag confluence with a missing page should be 1, got %d %s", code, errout.String())
	}
}

func TestRAGTicketGitHub(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/repos/o/r/issues/10") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"number":   10,
			"title":    "Big epic",
			"body":     "details",
			"state":    "open",
			"html_url": "https://github.com/o/r/issues/10",
			"type":     map[string]string{"name": "Epic"},
			"labels":   []map[string]string{{"name": "roadmap"}},
		})
	}))
	defer api.Close()
	ollama := stubOllama(t)
	defer ollama.Close()

	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{
		"rag", "github", "--ref", "o/r#10", "--token", "tok", "--base-url", api.URL,
		"--store", filepath.Join(root, "gh.db"), "--ollama", ollama.URL,
	}, &out, &errout); code != 0 {
		t.Fatalf("rag github: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "Indexed github ticket") || !strings.Contains(out.String(), "kind=epic") {
		t.Fatalf("unexpected output: %s", out.String())
	}
}

func TestRAGTicketGitLab(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/issues/7") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"iid":         7,
			"title":       "Do the thing",
			"description": "body",
			"state":       "opened",
			"web_url":     "https://gitlab.com/g/p/-/issues/7",
			"labels":      []string{"backend"},
		})
	}))
	defer api.Close()
	ollama := stubOllama(t)
	defer ollama.Close()

	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{
		"rag", "gitlab", "--ref", "g/p#7", "--token", "tok", "--base-url", api.URL,
		"--store", filepath.Join(root, "gl.db"), "--ollama", ollama.URL,
	}, &out, &errout); code != 0 {
		t.Fatalf("rag gitlab: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "Indexed gitlab ticket") {
		t.Fatalf("unexpected output: %s", out.String())
	}
}

func TestRAGTicketTrello(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/1/cards/abc123") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":     "abc123",
			"name":   "EPIC: Platform rewrite",
			"desc":   "umbrella",
			"url":    "https://trello.com/c/abc123",
			"closed": false,
			"labels": []map[string]string{{"name": "Roadmap"}},
			"board":  map[string]string{"name": "Delivery"},
		})
	}))
	defer api.Close()
	ollama := stubOllama(t)
	defer ollama.Close()

	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{
		"rag", "trello", "--card", "abc123", "--key", "k", "--token", "t", "--base-url", api.URL,
		"--store", filepath.Join(root, "tr.db"), "--ollama", ollama.URL,
	}, &out, &errout); code != 0 {
		t.Fatalf("rag trello: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "Indexed trello ticket") {
		t.Fatalf("unexpected output: %s", out.String())
	}
}

// ---- openRAG ----------------------------------------------------------------

func TestOpenRAGDefaultAndError(t *testing.T) {
	dir := t.TempDir()
	// A directory cannot be opened as the SQLite store.
	if _, _, err := openRAG(dir, ""); err == nil {
		t.Fatal("expected an error when the store path is a directory")
	}
	st, p, err := openRAG(filepath.Join(dir, "x.db"), "")
	if err != nil {
		t.Fatalf("openRAG: %v", err)
	}
	defer func() { _ = st.Close() }()
	if p == nil {
		t.Fatal("openRAG returned a nil pipeline")
	}
}

// ---- selectAgent / helpers --------------------------------------------------

func TestSelectAgent(t *testing.T) {
	var out bytes.Buffer
	if _, err := selectAgent(strings.NewReader(""), &out, nil); err == nil {
		t.Fatal("expected an error with no choices")
	}
	choices := []agent.Adapter{{Name: "claude"}}
	var out2 bytes.Buffer
	if _, err := selectAgent(strings.NewReader("bogus\n"), &out2, choices); err == nil {
		t.Fatal("expected an error for an unsupported selection")
	}
	var out3 bytes.Buffer
	a, err := selectAgent(strings.NewReader("claude\n"), &out3, choices)
	if err != nil || a.Name != "claude" {
		t.Fatalf("selectAgent = %+v, %v", a, err)
	}
}

// TestEscapeFinalDecodesArrowKeys proves both terminal encodings of an arrow
// key are decoded, including one with parameters, and that a non-escape byte is
// rejected instead of being mistaken for an arrow. The leading ESC is already
// consumed by the caller, so the inputs start after it.
func TestEscapeFinalDecodesArrowKeys(t *testing.T) {
	cases := []struct {
		in   string
		want byte
		ok   bool
	}{
		{"[B", 'B', true},    // CSI down (normal cursor mode)
		{"[A", 'A', true},    // CSI up
		{"OB", 'B', true},    // SS3 down (application cursor mode)
		{"OA", 'A', true},    // SS3 up
		{"[1;2B", 'B', true}, // CSI with parameters (modified key)
		{"[Z", 'Z', true},    // other final bytes are returned as-is
		{"x", 0, false},      // a plain byte is not a sequence
		{"", 0, false},       // a lone ESC has nothing to decode
	}
	for _, c := range cases {
		got, ok := escapeFinal(strings.NewReader(c.in))
		if ok != c.ok || (ok && got != c.want) {
			t.Fatalf("escapeFinal(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestShortHashAndHistoryText(t *testing.T) {
	if got := shortHash("short"); got != "short" {
		t.Fatalf("shortHash short = %q", got)
	}
	if got := shortHash("0123456789abcdef"); got != "0123456789ab" {
		t.Fatalf("shortHash long = %q", got)
	}

	var b strings.Builder
	historyText(&b, &githistory.History{Available: false, Reason: "no repository"})
	if !strings.Contains(b.String(), "unavailable") {
		t.Fatalf("unavailable history text: %q", b.String())
	}

	b.Reset()
	historyText(&b, &githistory.History{
		Available: true, Branch: "main", Head: "abcdef0123456789",
		Commits: 2, Authors: 1, FirstCommit: "2020-01-01", LastCommit: "2020-01-02",
		Truncated: true,
		Files:     []githistory.FileInfo{{Path: "a.go", Status: "tracked", Created: "2020-01-01", Modified: "2020-01-02", Commits: 2}},
	})
	s := b.String()
	if !strings.Contains(s, "Git history") || !strings.Contains(s, "truncated") || !strings.Contains(s, "a.go") {
		t.Fatalf("history text: %q", s)
	}
}

// ---- subagents --------------------------------------------------------------

func TestSubagentsUsageBranches(t *testing.T) {
	cases := [][]string{
		{"subagents"},                  // no subcommand
		{"subagents", "list", "extra"}, // list with extra arg
		{"subagents", "inspect"},       // inspect without a target
		{"subagents", "bogus"},         // unsupported
	}
	for _, args := range cases {
		var out, errout bytes.Buffer
		if code := Run(args, &out, &errout); code != 2 {
			t.Errorf("%v should be 2, got %d", args, code)
		}
	}
}

func TestSubagentsInstallBranches(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer

	// Missing --agent is a usage error.
	if code := Run([]string{"subagents", "install", root}, &out, &errout); code != 2 {
		t.Fatalf("subagents install without --agent should be 2, got %d", code)
	}

	// A malformed --set pair.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"subagents", "install", "--agent", "claude", "--set", "novalue", root}, &out, &errout); code != 2 {
		t.Fatalf("malformed --set should be 2, got %d %s", code, errout.String())
	}

	// An unknown role id.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"subagents", "install", "--agent", "claude", "--set", "notarole=x", root}, &out, &errout); code != 2 {
		t.Fatalf("unknown role should be 2, got %d %s", code, errout.String())
	}

	// An invalid scope.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"subagents", "install", "--agent", "claude", "--scope", "galaxy", root}, &out, &errout); code != 2 {
		t.Fatalf("invalid scope should be 2, got %d", code)
	}

	// A valid install with a role override and a main model.
	out.Reset()
	errout.Reset()
	if code := Run([]string{
		"subagents", "install", "--agent", "claude",
		"--main-model", "sonnet", "--set", "coder=sonnet", root,
	}, &out, &errout); code != 0 {
		t.Fatalf("subagents install: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), `"status": "installed"`) {
		t.Fatalf("unexpected output: %s", out.String())
	}
}

// ---- integrations -----------------------------------------------------------

func TestIntegrationsUsageBranches(t *testing.T) {
	cases := [][]string{
		{"integrations"},                      // no subcommand
		{"integrations", "list", "extra"},     // list with extra arg
		{"integrations", "inspect"},           // inspect without a name
		{"integrations", "install", "a", "b"}, // too many args
		{"integrations", "bogus"},             // unsupported
	}
	for _, args := range cases {
		var out, errout bytes.Buffer
		if code := Run(args, &out, &errout); code != 2 {
			t.Errorf("%v should be 2, got %d", args, code)
		}
	}
}

func TestIntegrationsInstallDryRun(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{"integrations", "install", "--dry-run", "--name", "search", root}, &out, &errout); code != 0 {
		t.Fatalf("integrations install --dry-run: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), `"dry_run": true`) {
		t.Fatalf("unexpected output: %s", out.String())
	}
}

// ---- agents -----------------------------------------------------------------

func TestAgentsUsageBranches(t *testing.T) {
	cases := [][]string{
		{"agents"},                           // no subcommand
		{"agents", "list", "extra"},          // list with extra arg
		{"agents", "inspect"},                // inspect without a name
		{"agents", "inspect", "nonexistent"}, // unknown target
		{"agents", "detect", "extra"},        // detect with extra arg
		{"agents", "bogus"},                  // unsupported
	}
	for _, args := range cases {
		var out, errout bytes.Buffer
		if code := Run(args, &out, &errout); code != 2 {
			t.Errorf("%v should be 2, got %d", args, code)
		}
	}
}

func TestAgentsInstallBranches(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer

	// Neither --agent nor --detected.
	if code := Run([]string{"agents", "install", root}, &out, &errout); code != 2 {
		t.Fatalf("install without a selector should be 2, got %d", code)
	}
	// Both selectors at once.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"agents", "install", "--agent", "claude", "--detected", root}, &out, &errout); code != 2 {
		t.Fatalf("install with both selectors should be 2, got %d", code)
	}
	// Invalid scope.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"agents", "install", "--agent", "claude", "--scope", "galaxy", root}, &out, &errout); code != 2 {
		t.Fatalf("install with an invalid scope should be 2, got %d", code)
	}
	// user scope must not take a directory.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"agents", "install", "--agent", "claude", "--scope", "user", root}, &out, &errout); code != 2 {
		t.Fatalf("install user scope with a dir should be 2, got %d", code)
	}
	// An unknown target name.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"agents", "install", "--agent", "no-such-tool", root}, &out, &errout); code != 2 {
		t.Fatalf("install with an unknown target should be 2, got %d", code)
	}
}

func TestAgentsInstallDetected(t *testing.T) {
	// A clean PATH and HOME so detection finds nothing.
	emptyPath := t.TempDir()
	t.Setenv("PATH", emptyPath)
	t.Setenv("HOME", t.TempDir())
	var out, errout bytes.Buffer
	if code := Run([]string{"agents", "install", "--detected", t.TempDir()}, &out, &errout); code != 1 {
		t.Fatalf("install --detected with no evidence should be 1, got %d %s", code, errout.String())
	}
	if !strings.Contains(errout.String(), "no targets selected") {
		t.Fatalf("expected a no-targets message: %s", errout.String())
	}
}

func TestAgentsValidateBranches(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer

	// Missing --agent.
	if code := Run([]string{"agents", "validate", root}, &out, &errout); code != 2 {
		t.Fatalf("validate without --agent should be 2, got %d", code)
	}
	// Unknown target.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"agents", "validate", "--agent", "no-such-tool", root}, &out, &errout); code != 2 {
		t.Fatalf("validate unknown target should be 2, got %d", code)
	}
	// Invalid scope.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"agents", "validate", "--agent", "claude", "--scope", "galaxy", root}, &out, &errout); code != 2 {
		t.Fatalf("validate invalid scope should be 2, got %d", code)
	}
	// A valid install validates.
	if code := Run([]string{"agents", "install", "--agent", "claude", root}, &out, &errout); code != 0 {
		t.Fatalf("install: %d %s", code, errout.String())
	}
	out.Reset()
	errout.Reset()
	// user scope reads HOME; nothing installed there, so it reports invalid.
	t.Setenv("HOME", t.TempDir())
	if code := Run([]string{"agents", "validate", "--agent", "claude", "--scope", "user"}, &out, &errout); code != 1 {
		t.Fatalf("validate user scope with no install should be 1, got %d %s", code, errout.String())
	}
}

func TestAgentsManageUserScope(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var out, errout bytes.Buffer
	// update in user scope against an empty home reports a refusal (exit 1).
	if code := Run([]string{"agents", "update", "--agent", "claude", "--scope", "user"}, &out, &errout); code != 1 {
		t.Fatalf("user-scope update with no install should be 1, got %d %s", code, errout.String())
	}
}

// ---- skill ------------------------------------------------------------------

func TestSkillUsageBranches(t *testing.T) {
	cases := [][]string{
		{"skill"},                     // no subcommand
		{"skill", "list", "extra"},    // list with extra arg
		{"skill", "inspect"},          // inspect without a slug
		{"skill", "inspect", "other"}, // wrong slug
		{"skill", "export"},           // export without --output
		{"skill", "bogus"},            // unsupported
	}
	for _, args := range cases {
		var out, errout bytes.Buffer
		if code := Run(args, &out, &errout); code != 2 {
			t.Errorf("%v should be 2, got %d", args, code)
		}
	}
}

// ---- symbols / validate -----------------------------------------------------

func TestSymbolsErrorBranches(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"symbols", "a", "b"}, &out, &errout); code != 2 {
		t.Fatalf("symbols with two dirs should be 2, got %d", code)
	}
	out.Reset()
	errout.Reset()
	// A missing directory makes the scan fail.
	if code := Run([]string{"symbols", filepath.Join(t.TempDir(), "missing")}, &out, &errout); code != 1 {
		t.Fatalf("symbols on a missing dir should be 1, got %d %s", code, errout.String())
	}
}

func TestValidateErrorBranches(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer

	// Missing --inventory.
	if code := Run([]string{"validate", root}, &out, &errout); code != 2 {
		t.Fatalf("validate without --inventory should be 2, got %d", code)
	}
	// Too many positional args.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"validate", "--inventory", "x", "a", "b"}, &out, &errout); code != 2 {
		t.Fatalf("validate with too many dirs should be 2, got %d", code)
	}
	// A file that does not exist.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"validate", "--inventory", filepath.Join(t.TempDir(), "missing.json"), root}, &out, &errout); code != 1 {
		t.Fatalf("validate with a missing inventory should be 1, got %d", code)
	}
	// A file that is not valid JSON.
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"validate", "--inventory", bad, root}, &out, &errout); code != 1 {
		t.Fatalf("validate with invalid JSON should be 1, got %d", code)
	}
}

// ---- prompt -----------------------------------------------------------------

func TestPromptUsageBranches(t *testing.T) {
	cases := [][]string{
		{"prompt"},                   // no subcommand
		{"prompt", "show", "a", "b"}, // too many directories
		{"prompt", "bogus"},          // unsupported
	}
	for _, args := range cases {
		var out, errout bytes.Buffer
		if code := Run(args, &out, &errout); code != 2 {
			t.Errorf("%v should be 2, got %d", args, code)
		}
	}
	var out, errout bytes.Buffer
	if code := Run([]string{"prompt", "show", "--help"}, &out, &errout); code != 0 {
		t.Fatalf("prompt show --help should be 0, got %d", code)
	}
}

// ---- setup / launch ---------------------------------------------------------

func TestSetupUsageAndUnknownAgent(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{"setup", "--agent", "no-such-tool", root}, &out, &errout); code != 2 {
		t.Fatalf("setup with an unknown agent should be 2, got %d", code)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"setup", "a", "b"}, &out, &errout); code != 2 {
		t.Fatalf("setup with two dirs should be 2, got %d", code)
	}
}

func TestLaunchUsageBranches(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{"analyze", "--yes", root}, &out, &errout); code != 2 {
		t.Fatalf("analyze --yes without --agent should be 2, got %d", code)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"analyze", "--agent", "no-such-tool", root}, &out, &errout); code != 2 {
		t.Fatalf("analyze with an unknown agent should be 2, got %d", code)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"analyze", "a", "b"}, &out, &errout); code != 2 {
		t.Fatalf("analyze with two dirs should be 2, got %d", code)
	}
}

// ---- history output file ----------------------------------------------------

func TestHistoryOutputFile(t *testing.T) {
	root := initGitRepo(t)
	dest := filepath.Join(t.TempDir(), "history.json")
	var out, errout bytes.Buffer
	if code := Run([]string{"history", "--no-cache", "--output", dest, root}, &out, &errout); code != 0 {
		t.Fatalf("history --output: %d %s", code, errout.String())
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("history artifact not written: %v", err)
	}
	// A second run must refuse to overwrite.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"history", "--no-cache", "--output", dest, root}, &out, &errout); code != 1 {
		t.Fatalf("second history --output should be 1, got %d", code)
	}
}

func TestHistoryUsageAndInvalidFormat(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{"history", "--format", "xml", root}, &out, &errout); code != 2 {
		t.Fatalf("history --format xml should be 2, got %d", code)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"history", "--max-commits", "0", root}, &out, &errout); code != 2 {
		t.Fatalf("history --max-commits 0 should be 2, got %d", code)
	}
}

// ---- search cache -----------------------------------------------------------

func TestSearchWritesCache(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "auth.go"), []byte("package auth\n\nfunc Login() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	if code := Run([]string{"search", "--query", "login", root}, &out, &errout); code != 0 {
		t.Fatalf("search: %d %s", code, errout.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".ai-context", "cache", "similar.json")); err != nil {
		t.Fatalf("cache not written: %v", err)
	}
}

func TestSearchUsageBranches(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"search", "--query", "x", "--limit", "0"}, &out, &errout); code != 2 {
		t.Fatalf("search --limit 0 should be 2, got %d", code)
	}
}
