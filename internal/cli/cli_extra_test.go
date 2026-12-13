package cli

import (
	"bytes"
	"encoding/json"
	"os"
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
