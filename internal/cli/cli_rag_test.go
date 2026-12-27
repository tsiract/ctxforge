package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/rag"
)

// initGitRepo creates a temporary Git repository with one committed file and
// returns its path. Tests skip when git is not on PATH.
func initGitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+root,
			"GIT_AUTHOR_DATE=2020-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2020-01-01T00:00:00Z")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "user.email", "t@example.com")
	run("config", "user.name", "Tester")
	run("config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("package a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "first")
	return root
}

func TestRAGUploadUsageErrors(t *testing.T) {
	var out, errout bytes.Buffer

	// No --file is a usage error before any work starts.
	if code := Run([]string{"rag", "upload"}, &out, &errout); code != 2 {
		t.Fatalf("rag upload without --file should be 2, got %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	// A file that does not exist fails to read and exits 1, not a usage error.
	missing := filepath.Join(t.TempDir(), "nonexist.txt")
	if code := Run([]string{"rag", "upload", "--file", missing}, &out, &errout); code != 1 {
		t.Fatalf("rag upload with a missing file should be 1, got %d %s", code, errout.String())
	}
}

func TestRAGTicketUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"jira", []string{"rag", "jira"}},
		{"confluence", []string{"rag", "confluence"}},
		{"github", []string{"rag", "github"}},
		{"gitlab", []string{"rag", "gitlab"}},
		{"trello", []string{"rag", "trello"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errout bytes.Buffer
			if code := Run(c.args, &out, &errout); code != 2 {
				t.Fatalf("%s without its required flag should be 2, got %d %s", c.name, code, errout.String())
			}
		})
	}
}

func TestRAGQueryDispatchErrors(t *testing.T) {
	var out, errout bytes.Buffer

	if code := Run([]string{"rag", "query"}, &out, &errout); code != 2 {
		t.Fatalf("rag query without --text should be 2, got %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"rag"}, &out, &errout); code != 2 {
		t.Fatalf("rag with no subcommand should be 2, got %d", code)
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"rag", "unknown"}, &out, &errout); code != 2 {
		t.Fatalf("rag with an unknown subcommand should be 2, got %d", code)
	}
}

func TestRAGUploadPipelineError(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(file, []byte("hello world\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	// A reachable store but an unreachable Ollama makes the embed step fail.
	// The store lives in a temp dir so the shared database is never touched.
	code := Run([]string{
		"rag", "upload",
		"--file", file,
		"--store", filepath.Join(t.TempDir(), "ctxforge.db"),
		"--ollama", "http://127.0.0.1:1",
	}, &out, &errout)
	if code != 1 {
		t.Fatalf("rag upload with an unreachable Ollama should be 1, got %d %s", code, errout.String())
	}
}

func TestIntegrationsInspectNames(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"integrations", "inspect", "search"}, &out, &errout); code != 0 {
		t.Fatalf("integrations inspect a valid name: %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	// An unknown template name is a usage error.
	if code := Run([]string{"integrations", "inspect", "zapier"}, &out, &errout); code != 2 {
		t.Fatalf("integrations inspect an unknown name should be 2, got %d", code)
	}
}

func TestIntegrationsInstallUnknownName(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"integrations", "install", "--name", "nonexistent", "--dry-run"}, &out, &errout); code != 1 {
		t.Fatalf("integrations install with an unknown name should be 1, got %d %s", code, errout.String())
	}
}

func TestSubagentsCommandVariants(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"subagents", "list"}, &out, &errout); code != 0 {
		t.Fatalf("subagents list: %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"subagents", "inspect", "claude"}, &out, &errout); code != 0 {
		t.Fatalf("subagents inspect claude: %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	// A target without a documented native format still receives the portable
	// role contract, so inspecting an unknown target succeeds (native=false)
	// rather than erroring.
	if code := Run([]string{"subagents", "inspect", "nonexistent"}, &out, &errout); code != 0 {
		t.Fatalf("subagents inspect an unknown target should be 0, got %d %s", code, errout.String())
	}
	var sup struct {
		Native bool `json:"native"`
	}
	if err := json.Unmarshal(out.Bytes(), &sup); err != nil {
		t.Fatalf("subagents inspect output is not valid JSON: %v\n%s", err, out.String())
	}
	if sup.Native {
		t.Fatal("an unknown target must not report a native subagent format")
	}
}

func TestServePortParsing(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer

	if code := Run([]string{"serve", "--port", "abc", root}, &out, &errout); code != 2 {
		t.Fatalf("serve --port abc should be 2, got %d", code)
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"serve", "--port", "-1", root}, &out, &errout); code != 2 {
		t.Fatalf("serve --port -1 should be 2, got %d", code)
	}
}

func TestMCPBogusFlag(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"mcp", "--bogus"}, &out, &errout); code != 2 {
		t.Fatalf("mcp with an unknown flag should be 2, got %d", code)
	}
}

func TestHistoryFormatsAndLimit(t *testing.T) {
	root := initGitRepo(t)
	var out, errout bytes.Buffer

	if code := Run([]string{"history", "--format", "json", "--no-cache", root}, &out, &errout); code != 0 {
		t.Fatalf("history --format json: %d %s", code, errout.String())
	}
	if !json.Valid(out.Bytes()) {
		t.Fatalf("history --format json output is not valid JSON:\n%s", out.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"history", "--format", "text", "--no-cache", root}, &out, &errout); code != 0 {
		t.Fatalf("history --format text: %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"history", "--max-commits", "1", "--no-cache", root}, &out, &errout); code != 0 {
		t.Fatalf("history --max-commits 1: %d %s", code, errout.String())
	}
}

func TestSearchQueryFlags(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "auth.go"), []byte("package auth\n\nfunc Login() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	if code := Run([]string{"search", "--query", "test", "--limit", "5", "--no-cache", root}, &out, &errout); code != 0 {
		t.Fatalf("search --query test --limit 5 --no-cache: %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"search", root}, &out, &errout); code != 2 {
		t.Fatalf("search without --query should be 2, got %d", code)
	}
}

func TestInventoryDirOutputAndUsage(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "app.py"), []byte("print('hi')\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer

	if code := Run([]string{"inventory", root}, &out, &errout); code != 0 {
		t.Fatalf("inventory on a directory: %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	dest := filepath.Join(t.TempDir(), "inventory.json")
	if code := Run([]string{"inventory", "--output", dest, root}, &out, &errout); code != 0 {
		t.Fatalf("inventory --output: %d %s", code, errout.String())
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("inventory artifact not written: %v", err)
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"inventory", "a", "b"}, &out, &errout); code != 2 {
		t.Fatalf("inventory with too many args should be 2, got %d", code)
	}
}

// TestEmbedKeyNotice checks the startup warning fires only when the primary
// provider is hosted and keyless, and that it names the provider and the setting
// the user must add to restore dense retrieval.
func TestEmbedKeyNotice(t *testing.T) {
	cases := []struct {
		name  string
		chain []rag.EmbedConfig
		want  bool // whether a notice is expected
	}{
		{"hosted without key", []rag.EmbedConfig{{Provider: rag.ProviderCloudflare}}, true},
		{"hosted with key", []rag.EmbedConfig{{Provider: rag.ProviderCloudflare, APIKey: "k"}}, false},
		{"local primary", []rag.EmbedConfig{{Provider: rag.ProviderOllama}}, false},
		{"empty chain", nil, false},
	}
	for _, tc := range cases {
		got := embedKeyNotice(tc.chain)
		if (got != "") != tc.want {
			t.Errorf("%s: embedKeyNotice = %q, want non-empty=%v", tc.name, got, tc.want)
		}
	}

	notice := embedKeyNotice([]rag.EmbedConfig{{Provider: rag.ProviderCloudflare}})
	for _, want := range []string{rag.ProviderCloudflare, "CTXFORGE_EMBED_API_KEY"} {
		if !strings.Contains(notice, want) {
			t.Errorf("notice should mention %q:\n%s", want, notice)
		}
	}
}
