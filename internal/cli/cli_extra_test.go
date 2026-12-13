package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionCommand(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"version"}, &out, &errout); code != 0 {
		t.Fatalf("version: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "0.1.0-dev") {
		t.Fatalf("version output missing the version string: %s", out.String())
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"version", "extra"}, &out, &errout); code != 2 {
		t.Fatalf("version with extra args should be a usage error, got %d", code)
	}
}

func TestPromptShow(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer

	if code := Run([]string{"prompt", "show", "--tool", "claude", root}, &out, &errout); code != 0 {
		t.Fatalf("prompt show --tool claude: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "# Context Forge") || !strings.Contains(out.String(), "ctxforge-analyze") {
		t.Fatalf("unexpected prompt text: %s", out.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"prompt", "show", "--tool", "claude", "--json", root}, &out, &errout); code != 0 {
		t.Fatalf("prompt show --json: %d %s", code, errout.String())
	}
	var profile map[string]any
	if err := json.Unmarshal(out.Bytes(), &profile); err != nil {
		t.Fatalf("prompt --json is not valid JSON: %v\n%s", err, out.String())
	}
	for _, key := range []string{"tool", "template"} {
		if _, ok := profile[key]; !ok {
			t.Fatalf("prompt --json missing %q: %s", key, out.String())
		}
	}
	if !strings.Contains(out.String(), "features") {
		t.Fatalf("prompt --json missing the features profile: %s", out.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"prompt", "show", "--tool", "copilot", root}, &out, &errout); code != 0 {
		t.Fatalf("prompt show --tool copilot: %d %s", code, errout.String())
	}
	if strings.TrimSpace(out.String()) == "" {
		t.Fatal("copilot prompt is empty")
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"prompt", "show", root}, &out, &errout); code != 0 {
		t.Fatalf("prompt show default tool: %d %s", code, errout.String())
	}
	if strings.TrimSpace(out.String()) == "" {
		t.Fatal("default prompt is empty")
	}
}

func TestQuestionsListEmptyAndAfterAdd(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer

	// No questions directory yet: an empty list, not an error.
	if code := Run([]string{"questions", "list", root}, &out, &errout); code != 0 {
		t.Fatalf("empty questions list: %d %s", code, errout.String())
	}
	var empty []map[string]any
	if err := json.Unmarshal(out.Bytes(), &empty); err != nil {
		t.Fatalf("empty list is not valid JSON: %v\n%s", err, out.String())
	}
	if len(empty) != 0 {
		t.Fatalf("expected an empty list, got: %s", out.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"questions", "add", "--question", "What auth?", "--id", "q-test", root}, &out, &errout); code != 0 {
		t.Fatalf("add: %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"questions", "list", root}, &out, &errout); code != 0 {
		t.Fatalf("list after add: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "q-test") {
		t.Fatalf("list missing the added question: %s", out.String())
	}
}

func TestQuestionsShow(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer

	if code := Run([]string{"questions", "add", "--question", "What auth?", "--id", "q-show", root}, &out, &errout); code != 0 {
		t.Fatalf("add: %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"questions", "show", "q-show", root}, &out, &errout); code != 0 {
		t.Fatalf("show existing question: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "What auth?") {
		t.Fatalf("show output missing the question text: %s", out.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"questions", "show", "no-such-question", root}, &out, &errout); code != 1 {
		t.Fatalf("show missing question should be 1, got %d %s", code, errout.String())
	}
}

func TestQuestionsAdd(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer

	if code := Run([]string{"questions", "add", "--question", "What auth?", "--id", "q-test", "--why", "needed", "--priority", "required", root}, &out, &errout); code != 0 {
		t.Fatalf("add: %d %s", code, errout.String())
	}
	path := filepath.Join(root, ".ai-context", "questions", "q-test.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("question file not created at %s: %v", path, err)
	}
	if !strings.Contains(string(data), "What auth?") {
		t.Fatalf("question file missing the text: %s", data)
	}

	// Missing --question is a usage error.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"questions", "add", "--id", "q-missing", root}, &out, &errout); code != 2 {
		t.Fatalf("add without --question should be 2, got %d", code)
	}
}

func TestQuestionsAnswer(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer

	if code := Run([]string{"questions", "add", "--question", "What auth?", "--id", "q-ans", root}, &out, &errout); code != 0 {
		t.Fatalf("add: %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"questions", "answer", "--answer", "OIDC", "--respondent", "tester", "q-ans", root}, &out, &errout); code != 0 {
		t.Fatalf("answer: %d %s", code, errout.String())
	}

	// Confirm the answer was persisted by reading the question back.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"questions", "show", "q-ans", root}, &out, &errout); code != 0 {
		t.Fatalf("show answered question: %d %s", code, errout.String())
	}
	var q struct {
		Answer     string `json:"answer"`
		Respondent string `json:"respondent"`
		Status     string `json:"status"`
	}
	if err := json.Unmarshal(out.Bytes(), &q); err != nil {
		t.Fatalf("show output is not valid JSON: %v\n%s", err, out.String())
	}
	if q.Answer != "OIDC" || q.Respondent != "tester" || q.Status != "answered" {
		t.Fatalf("answer was not persisted: %+v", q)
	}

	// An empty answer is a usage error.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"questions", "answer", "--answer", "", "q-ans", root}, &out, &errout); code != 2 {
		t.Fatalf("empty answer should be 2, got %d", code)
	}
}

func TestRewriteCatalog(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"rewrite", "catalog"}, &out, &errout); code != 0 {
		t.Fatalf("catalog: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), `"id": "rust"`) || !strings.Contains(out.String(), `"id": "go"`) {
		t.Fatalf("catalog missing expected targets: %s", out.String())
	}
}

func TestRewriteSuggest(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	if code := Run([]string{"rewrite", "suggest", root}, &out, &errout); code != 0 {
		t.Fatalf("suggest: %d %s", code, errout.String())
	}
	var suggestion map[string]any
	if err := json.Unmarshal(out.Bytes(), &suggestion); err != nil {
		t.Fatalf("suggest output is not valid JSON: %v\n%s", err, out.String())
	}
}

func TestRewriteBoardAndPlan(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer

	if code := Run([]string{"rewrite", "board", root}, &out, &errout); code != 0 {
		t.Fatalf("board: %d %s", code, errout.String())
	}
	if strings.TrimSpace(out.String()) == "" {
		t.Fatal("board output is empty")
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"rewrite", "plan", root}, &out, &errout); code != 0 {
		t.Fatalf("plan: %d %s", code, errout.String())
	}
}

func TestRagQueryUsage(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"rag", "query"}, &out, &errout); code != 2 {
		t.Fatalf("rag query without --text should be 2, got %d %s", code, errout.String())
	}
}

func TestServeInvalidPort(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer
	// An out-of-range port is rejected before the server ever binds.
	if code := Run([]string{"serve", "--port", "70000", root}, &out, &errout); code != 2 {
		t.Fatalf("invalid port should be 2, got %d %s", code, errout.String())
	}
}

func TestMcpBadFlags(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"mcp", "--not-a-flag"}, &out, &errout); code != 2 {
		t.Fatalf("mcp with an unknown flag should be 2, got %d", code)
	}
}

func TestPackCommand(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer

	if code := Run([]string{"pack", root}, &out, &errout); code != 0 {
		t.Fatalf("pack: %d %s", code, errout.String())
	}
	if strings.TrimSpace(out.String()) == "" {
		t.Fatal("pack output is empty")
	}

	// The smallest accepted budget is 4000 bytes.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"pack", "--budget", "4000", root}, &out, &errout); code != 0 {
		t.Fatalf("pack --budget 4000: %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"pack", "--budget", "10", root}, &out, &errout); code != 2 {
		t.Fatalf("pack --budget 10 should be 2, got %d", code)
	}
}

func TestExtractOutputFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "app.py"), []byte("print('hi')\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "facts.json")
	var out, errout bytes.Buffer

	if code := Run([]string{"extract", "--output", dest, root}, &out, &errout); code != 0 {
		t.Fatalf("extract --output: %d %s", code, errout.String())
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("extract artifact not written: %v", err)
	}
	var facts map[string]any
	if err := json.Unmarshal(data, &facts); err != nil {
		t.Fatalf("artifact is not valid JSON: %v", err)
	}

	// A second run must refuse to overwrite the existing artifact.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"extract", "--output", dest, root}, &out, &errout); code != 1 {
		t.Fatalf("second extract --output should be 1, got %d", code)
	}
}

func TestRewriteCardLifecycle(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer

	// Rust is offered as an upgrade over a Go backend, so the card is accepted.
	if code := Run([]string{"rewrite", "add", "--target", "rust", root}, &out, &errout); code != 0 {
		t.Fatalf("add: %d %s", code, errout.String())
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"rewrite", "board", root}, &out, &errout); code != 0 {
		t.Fatalf("board: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "rust") {
		t.Fatalf("board missing the added card: %s", out.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"rewrite", "move", "--target", "rust", "--column", "planned", root}, &out, &errout); code != 0 {
		t.Fatalf("move: %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"rewrite", "handoff", "--target", "rust", "--agent", "claude", root}, &out, &errout); code != 0 {
		t.Fatalf("handoff: %d %s", code, errout.String())
	}

	// A state change is only allowed on a handed-off card.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"rewrite", "state", "--target", "rust", "--state", "done", root}, &out, &errout); code != 0 {
		t.Fatalf("state: %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"rewrite", "remove", "--target", "rust", root}, &out, &errout); code != 0 {
		t.Fatalf("remove: %d %s", code, errout.String())
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"rewrite", "board", root}, &out, &errout); code != 0 {
		t.Fatalf("board after remove: %d %s", code, errout.String())
	}
	if strings.Contains(out.String(), "rust") {
		t.Fatalf("card still present after remove: %s", out.String())
	}
}

func TestRewriteAddMissingTarget(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{"rewrite", "add", root}, &out, &errout); code != 2 {
		t.Fatalf("add without --target should be 2, got %d %s", code, errout.String())
	}
}

func TestSkillList(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"skill", "list"}, &out, &errout); code != 0 {
		t.Fatalf("skill list: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "ctxforge-analyze") {
		t.Fatalf("skill list missing the bundle slug: %s", out.String())
	}
}

func TestAgentsListDetectInspect(t *testing.T) {
	var out, errout bytes.Buffer

	if code := Run([]string{"agents", "list"}, &out, &errout); code != 0 {
		t.Fatalf("agents list: %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"agents", "detect"}, &out, &errout); code != 0 {
		t.Fatalf("agents detect: %d %s", code, errout.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"agents", "inspect", "claude"}, &out, &errout); code != 0 {
		t.Fatalf("agents inspect claude: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), `"id": "claude"`) {
		t.Fatalf("agents inspect output missing the id: %s", out.String())
	}
}

func TestSubagentsList(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"subagents", "list"}, &out, &errout); code != 0 {
		t.Fatalf("subagents list: %d %s", code, errout.String())
	}
	if strings.TrimSpace(out.String()) == "" {
		t.Fatal("subagents list output is empty")
	}
}

func TestIntegrationsListAndInspect(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"integrations", "list"}, &out, &errout); code != 0 {
		t.Fatalf("integrations list: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "search") {
		t.Fatalf("integrations list missing templates: %s", out.String())
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"integrations", "inspect", "search"}, &out, &errout); code != 0 {
		t.Fatalf("integrations inspect search: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "workflow") {
		t.Fatalf("integrations inspect output missing the workflow: %s", out.String())
	}
}

func TestHistoryTextFormat(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+root)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "user.email", "t@example.com")
	run("config", "user.name", "Tester")
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("package a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "first")

	var out, errout bytes.Buffer
	if code := Run([]string{"history", "--format", "text", "--no-cache", root}, &out, &errout); code != 0 {
		t.Fatalf("history --format text: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "Git history") {
		t.Fatalf("history text output missing the heading: %s", out.String())
	}
}

func TestSearchNoCache(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "auth.go"), []byte("package auth\n\nfunc Login() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	if code := Run([]string{"search", "--query", "test", "--no-cache", root}, &out, &errout); code != 0 {
		t.Fatalf("search --no-cache: %d %s", code, errout.String())
	}
	var res struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("search output is not valid JSON: %v\n%s", err, out.String())
	}
	if res.Query != "test" {
		t.Fatalf("search echoed %q, want %q", res.Query, "test")
	}
}

func TestInventoryOutputFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "app.py"), []byte("print('hi')\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "inventory.json")
	var out, errout bytes.Buffer
	if code := Run([]string{"inventory", "--output", dest, root}, &out, &errout); code != 0 {
		t.Fatalf("inventory --output: %d %s", code, errout.String())
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("inventory artifact not written: %v", err)
	}
	var inv map[string]any
	if err := json.Unmarshal(data, &inv); err != nil {
		t.Fatalf("inventory artifact is not valid JSON: %v", err)
	}
}

func TestSymbolsOnGoCode(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	if code := Run([]string{"symbols", root}, &out, &errout); code != 0 {
		t.Fatalf("symbols: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), `"name": "main"`) {
		t.Fatalf("symbols output missing the function: %s", out.String())
	}
}
