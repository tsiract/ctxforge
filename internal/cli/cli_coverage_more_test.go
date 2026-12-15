package cli

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/agent"
	"github.com/tsiract/ctxforge/internal/githistory"
)

// fakeExecutable writes a no-op executable named name into a fresh temp dir and
// returns that directory so a test can put it first on PATH.
func fakeExecutable(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// ---- help / bad-flag / usage tables ----------------------------------------

// TestHelpBranchesReturnZero drives the flag.ErrHelp branch of every command.
func TestHelpBranchesReturnZero(t *testing.T) {
	cases := [][]string{
		{"extract", "--help"},
		{"search", "--help"},
		{"pack", "--help"},
		{"inventory", "--help"},
		{"symbols", "--help"},
		{"validate", "--help"},
		{"history", "--help"},
		{"setup", "--help"},
		{"init", "--help"},
		{"serve", "--help"},
		{"mcp", "--help"},
		{"prompt", "show", "--help"},
		{"rewrite", "catalog", "--help"},
		{"rewrite", "suggest", "--help"},
		{"rewrite", "board", "--help"},
		{"rewrite", "plan", "--help"},
		{"rewrite", "add", "--help"},
		{"rewrite", "ticket", "--help"},
		{"rewrite", "move", "--help"},
		{"rewrite", "pickup", "--help"},
		{"rewrite", "reopen", "--help"},
		{"rewrite", "remove", "--help"},
		{"questions", "list", "--help"},
		{"questions", "show", "--help"},
		{"questions", "add", "--help"},
		{"questions", "answer", "--help"},
		{"skill", "export", "--help"},
		{"subagents", "install", "--help"},
		{"integrations", "install", "--help"},
		{"agents", "install", "--help"},
		{"agents", "validate", "--help"},
		{"agents", "update", "--help"},
		{"agents", "repair", "--help"},
		{"agents", "uninstall", "--help"},
		{"analyze", "--help"},
		{"rag", "upload", "--help"},
		{"rag", "jira", "--help"},
		{"rag", "confluence", "--help"},
		{"rag", "github", "--help"},
		{"rag", "gitlab", "--help"},
		{"rag", "trello", "--help"},
		{"rag", "query", "--help"},
	}
	for _, args := range cases {
		var out, errout bytes.Buffer
		if code := Run(args, &out, &errout); code != 0 {
			t.Errorf("%v should be 0, got %d (%s)", args, code, errout.String())
		}
	}
}

// TestBadFlagBranches returns 2 without crashing when an unknown flag is passed.
func TestBadFlagBranches(t *testing.T) {
	cases := [][]string{
		{"extract", "--nope"},
		{"search", "--nope"},
		{"pack", "--nope"},
		{"inventory", "--nope"},
		{"symbols", "--nope"},
		{"validate", "--nope"},
		{"history", "--nope"},
		{"setup", "--nope"},
		{"init", "--nope"},
		{"serve", "--nope"},
		{"mcp", "--nope"},
		{"prompt", "show", "--nope"},
		{"rewrite", "catalog", "--nope"},
		{"rewrite", "suggest", "--nope"},
		{"questions", "list", "--nope"},
		{"questions", "show", "--nope"},
		{"questions", "add", "--nope"},
		{"questions", "answer", "x", "--nope"},
		{"skill", "export", "--nope"},
		{"subagents", "install", "--nope"},
		{"integrations", "install", "--nope"},
		{"agents", "install", "--nope"},
		{"agents", "validate", "--nope"},
		{"agents", "update", "--nope"},
		{"analyze", "--nope"},
		{"rag", "upload", "--nope"},
		{"rag", "jira", "--nope"},
		{"rag", "confluence", "--nope"},
		{"rag", "github", "--nope"},
		{"rag", "query", "--nope"},
	}
	for _, args := range cases {
		var out, errout bytes.Buffer
		if code := Run(args, &out, &errout); code != 2 {
			t.Errorf("%v should be 2, got %d", args, code)
		}
	}
}

// TestUsageBranches cover the usage guards that do not involve a parse error.
func TestUsageBranches(t *testing.T) {
	cases := [][]string{
		{"rewrite"},                          // no subcommand
		{"rewrite", "bogus"},                 // unsupported
		{"rewrite", "add"},                   // no --target
		{"rewrite", "ticket"},                // no --title
		{"rewrite", "move"},                  // no --target/--column
		{"rewrite", "reopen"},                // no --target/--comment
		{"rewrite", "remove"},                // no --target
		{"rewrite", "suggest", "a", "b"},     // two directories
		{"questions"},                        // no subcommand
		{"questions", "bogus"},               // unsupported
		{"questions", "list", "a", "b"},      // two directories
		{"questions", "show"},                // no id
		{"questions", "add"},                 // no --question
		{"questions", "answer", "x"},         // no --answer
		{"pack", "--budget", "100"},          // budget too small
		{"extract", "--tag", "x", "a", "b"},  // two directories
		{"extract", "--max-files", "-1"},     // negative max-files
		{"search", "--query", "x", "a", "b"}, // two directories
	}
	for _, args := range cases {
		var out, errout bytes.Buffer
		if code := Run(args, &out, &errout); code != 2 {
			t.Errorf("%v should be 2, got %d", args, code)
		}
	}
}

// TestRunWithInputTopLevel covers the no-argument and help entry points.
func TestRunWithInputTopLevel(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run(nil, &out, &errout); code != 0 || !strings.Contains(out.String(), "ctxforge") {
		t.Fatalf("no args should print help and return 0, got %d", code)
	}
	out.Reset()
	if code := Run([]string{"help"}, &out, &errout); code != 0 {
		t.Fatalf("help should return 0, got %d", code)
	}
	out.Reset()
	if code := Run([]string{"version"}, &out, &errout); code != 0 {
		t.Fatalf("version should return 0, got %d", code)
	}
}

// ---- question ---------------------------------------------------------------

type zeroByteReader struct{}

func (zeroByteReader) Read([]byte) (int, error) { return 0, nil }

func TestQuestionBranches(t *testing.T) {
	var out bytes.Buffer
	if _, err := question(zeroByteReader{}, &out, "p"); err == nil {
		t.Fatal("expected an error when the reader returns 0 bytes")
	}
	out.Reset()
	if _, err := question(strings.NewReader(strings.Repeat("a", 5000)), &out, "p"); err == nil {
		t.Fatal("expected an error for a response that is too long")
	}
	out.Reset()
	v, err := question(strings.NewReader("hello\n"), &out, "p")
	if err != nil || v != "hello" {
		t.Fatalf("question = %q, %v", v, err)
	}
}

// ---- rewrite ----------------------------------------------------------------

func TestRewriteFlows(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer

	steps := []struct {
		args []string
		code int
	}{
		{[]string{"rewrite", "catalog"}, 0},
		{[]string{"rewrite", "suggest", root}, 0},
		{[]string{"rewrite", "board", root}, 0},
		{[]string{"rewrite", "plan", root}, 0},
		{[]string{"rewrite", "add", "--target", "rust", root}, 0},
		{[]string{"rewrite", "move", "--target", "rust", "--column", "todo", root}, 0},
		{[]string{"rewrite", "add", "--target", "sqlc", "--note", "db layer", root}, 0},
		{[]string{"rewrite", "ticket", "--title", "Add export button", "--area", "frontend", "--note", "report page", root}, 0},
		{[]string{"rewrite", "remove", "--target", "sqlc", root}, 0},
		// error paths
		{[]string{"rewrite", "add", "--target", "nope", root}, 1},
		{[]string{"rewrite", "move", "--target", "sqlc", "--column", "doing", root}, 1},  // removed: not on the board
		{[]string{"rewrite", "add", "--target", "rust", root}, 1},                        // already on the board
		{[]string{"rewrite", "reopen", "--target", "rust", "--comment", "why", root}, 1}, // rust is in Todo, not Done
	}
	for _, s := range steps {
		out.Reset()
		errout.Reset()
		if code := Run(s.args, &out, &errout); code != s.code {
			t.Fatalf("%v = %d (want %d): %s", s.args, code, s.code, errout.String())
		}
	}
}

// ---- questions --------------------------------------------------------------

func TestQuestionsFlows(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer

	if code := Run([]string{"questions", "list", root}, &out, &errout); code != 0 {
		t.Fatalf("questions list: %d %s", code, errout.String())
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"questions", "add", "--id", "q1", "--question", "Which queue?", "--priority", "blocking", root}, &out, &errout); code != 0 {
		t.Fatalf("questions add: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "Recorded question q1") {
		t.Fatalf("unexpected add output: %s", out.String())
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"questions", "show", "q1", root}, &out, &errout); code != 0 {
		t.Fatalf("questions show: %d %s", code, errout.String())
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"questions", "answer", "--answer", "Use Redis", "q1", root}, &out, &errout); code != 0 {
		t.Fatalf("questions answer: %d %s", code, errout.String())
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"questions", "show", "missing", root}, &out, &errout); code != 1 {
		t.Fatalf("questions show missing id should be 1, got %d %s", code, errout.String())
	}

	// A questions directory that is a file makes List fail.
	root2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root2, ".ai-context"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root2, ".ai-context", "questions"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"questions", "list", root2}, &out, &errout); code != 1 {
		t.Fatalf("questions list over a file should be 1, got %d %s", code, errout.String())
	}
}

// ---- setup / launch ---------------------------------------------------------

func TestSetupFlows(t *testing.T) {
	var out, errout bytes.Buffer

	root := t.TempDir()
	if code := Run([]string{"setup", "--agent", "claude", root}, &out, &errout); code != 0 {
		t.Fatalf("first setup: %d %s", code, errout.String())
	}
	// A second run with no --agent reuses the agent recorded by the first.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"setup", root}, &out, &errout); code != 0 {
		t.Fatalf("second setup: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "Reusing agent") {
		t.Fatalf("expected the recorded agent to be reused: %s", out.String())
	}

	// No --agent and no recorded state: the interactive prompt hits EOF.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"setup", t.TempDir()}, &out, &errout); code != 1 {
		t.Fatalf("setup without an agent and empty input should be 1, got %d %s", code, errout.String())
	}

	// A root that is a regular file makes the install fail.
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"setup", "--agent", "claude", file}, &out, &errout); code != 1 {
		t.Fatalf("setup over a file should be 1, got %d %s", code, errout.String())
	}

	// .ai-context exists as a file: the state directory cannot be created.
	root3 := t.TempDir()
	if err := os.WriteFile(filepath.Join(root3, ".ai-context"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"setup", "--agent", "claude", root3}, &out, &errout); code != 1 {
		t.Fatalf("setup with a .ai-context file should be 1, got %d %s", code, errout.String())
	}

	// A malformed setup.json is ignored and the setup proceeds.
	root4 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root4, ".ai-context"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root4, ".ai-context", "setup.json"), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"setup", "--agent", "claude", root4}, &out, &errout); code != 0 {
		t.Fatalf("setup with a malformed setup.json should still succeed, got %d %s", code, errout.String())
	}
}

func installSkill(t *testing.T, root, name string) {
	t.Helper()
	a, ok := agent.Find(name)
	if !ok {
		t.Fatalf("no adapter for %q", name)
	}
	if _, err := agent.Install(root, a); err != nil {
		t.Fatalf("install %s skill: %v", name, err)
	}
}

func TestLaunchBranches(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer

	// A target whose CLI is not installed is refused with an install hint.
	if code := Run([]string{"analyze", "--agent", "cursor", root}, &out, &errout); code != 1 {
		t.Fatalf("analyze cursor should be 1, got %d %s", code, errout.String())
	}

	// The CLI is not on PATH.
	t.Setenv("PATH", t.TempDir())
	out.Reset()
	errout.Reset()
	if code := Run([]string{"analyze", "--agent", "claude", root}, &out, &errout); code != 1 {
		t.Fatalf("analyze claude without the CLI should be 1, got %d %s", code, errout.String())
	}

	// The CLI exists but the skill is not installed, so Verify fails.
	bin := fakeExecutable(t, "claude")
	t.Setenv("PATH", bin)
	out.Reset()
	errout.Reset()
	if code := Run([]string{"analyze", "--agent", "claude", root}, &out, &errout); code != 1 {
		t.Fatalf("analyze without the skill should be 1, got %d %s", code, errout.String())
	}

	// Prompt hits EOF after the skill is installed.
	skroot := t.TempDir()
	installSkill(t, skroot, "claude")
	out.Reset()
	errout.Reset()
	if code := RunWithInput([]string{"analyze", "--agent", "claude", skroot}, strings.NewReader(""), &out, &errout); code != 1 {
		t.Fatalf("analyze with EOF input should be 1, got %d %s", code, errout.String())
	}
}

func TestLaunchDeepFlow(t *testing.T) {
	root := t.TempDir()
	installSkill(t, root, "claude")
	t.Setenv("PATH", fakeExecutable(t, "claude"))

	var out, errout bytes.Buffer
	// Answers the model prompt, the effort prompt and the confirmation.
	in := strings.NewReader("sonnet\nhigh\ny\n")
	if code := RunWithInput([]string{"analyze", "--agent", "claude", root}, in, &out, &errout); code != 0 {
		t.Fatalf("analyze deep flow: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "Launching claude") {
		t.Fatalf("unexpected output: %s", out.String())
	}

	// Declining the confirmation cancels.
	out.Reset()
	errout.Reset()
	in = strings.NewReader("sonnet\nhigh\nn\n")
	if code := RunWithInput([]string{"analyze", "--agent", "claude", root}, in, &out, &errout); code != 1 {
		t.Fatalf("analyze cancel should be 1, got %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "Cancelled.") {
		t.Fatalf("expected a cancellation notice: %s", out.String())
	}
}

func TestLaunchCopilotEffort(t *testing.T) {
	root := t.TempDir()
	installSkill(t, root, "copilot")
	t.Setenv("PATH", fakeExecutable(t, "copilot"))

	var out, errout bytes.Buffer
	// copilot rejects an effort flag: the Args step errors after the model prompt.
	in := strings.NewReader("gpt\ny\n")
	if code := RunWithInput([]string{"analyze", "--agent", "copilot", "--effort", "high", root}, in, &out, &errout); code != 1 {
		t.Fatalf("analyze copilot with effort should be 1, got %d %s", code, errout.String())
	}
}

// ---- agents -----------------------------------------------------------------

func TestAgentsSuccessListInspectDetect(t *testing.T) {
	var out, errout bytes.Buffer
	for _, args := range [][]string{
		{"agents", "list"},
		{"agents", "inspect", "claude"},
		{"agents", "detect"},
	} {
		out.Reset()
		errout.Reset()
		if code := Run(args, &out, &errout); code != 0 {
			t.Errorf("%v = %d: %s", args, code, errout.String())
		}
	}
}

func TestAgentsInstallDetectedSelection(t *testing.T) {
	// Only a fake claude on PATH, so detection selects exactly one target.
	t.Setenv("PATH", fakeExecutable(t, "claude"))
	t.Setenv("HOME", t.TempDir())
	var out, errout bytes.Buffer
	if code := Run([]string{"agents", "install", "--detected", t.TempDir()}, &out, &errout); code != 0 {
		t.Fatalf("agents install --detected: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), `"target": "claude"`) {
		t.Fatalf("expected claude to be selected: %s", out.String())
	}
}

func TestAgentsInstallConflict(t *testing.T) {
	root := t.TempDir()
	// A pre-existing, different SKILL.md makes the managed install fail.
	dir := filepath.Join(root, ".claude", "skills", "ctxforge-analyze")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	if code := Run([]string{"agents", "install", "--agent", "claude", root}, &out, &errout); code != 1 {
		t.Fatalf("agents install over a conflict should be 1, got %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "conflict or error") {
		t.Fatalf("expected a conflict status: %s", out.String())
	}
}

func TestAgentsInstallUserScope(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var out, errout bytes.Buffer
	if code := Run([]string{"agents", "install", "--agent", "claude", "--scope", "user"}, &out, &errout); code != 0 {
		t.Fatalf("agents install user scope: %d %s", code, errout.String())
	}
}

func TestAgentsManageUnknownTarget(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"agents", "update", "--agent", "no-such-tool"}, &out, &errout); code != 2 {
		t.Fatalf("agents update with an unknown target should be 2, got %d", code)
	}
}

// ---- integrations / skill ---------------------------------------------------

func TestIntegrationsListAndInstall(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"integrations", "list"}, &out, &errout); code != 0 {
		t.Fatalf("integrations list: %d %s", code, errout.String())
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"integrations", "install", "--name", "search", t.TempDir()}, &out, &errout); code != 0 {
		t.Fatalf("integrations install search: %d %s", code, errout.String())
	}
}

func TestSkillListInspectExport(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"skill", "list"}, &out, &errout); code != 0 {
		t.Fatalf("skill list: %d %s", code, errout.String())
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"skill", "inspect", "ctxforge-analyze"}, &out, &errout); code != 0 {
		t.Fatalf("skill inspect: %d %s", code, errout.String())
	}
	out.Reset()
	errout.Reset()
	dest := filepath.Join(t.TempDir(), "skill.zip")
	if code := Run([]string{"skill", "export", "--output", dest}, &out, &errout); code != 0 {
		t.Fatalf("skill export: %d %s", code, errout.String())
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("skill export wrote no file: %v", err)
	}
}

// ---- extract / search / pack / history -------------------------------------

func TestExtractBranches(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	if code := Run([]string{"extract", root}, &out, &errout); code != 0 {
		t.Fatalf("extract: %d %s", code, errout.String())
	}
	// A tag with no evidence reports it and exits 1.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"extract", "--tag", "rust,", root}, &out, &errout); code != 1 {
		t.Fatalf("extract with a missing tag should be 1, got %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "No evidence for tag") {
		t.Fatalf("expected a no-evidence note: %s", out.String())
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"extract", filepath.Join(root, "missing")}, &out, &errout); code != 1 {
		t.Fatalf("extract missing dir should be 1, got %d %s", code, errout.String())
	}
}

func TestSearchGitBranches(t *testing.T) {
	root := initGitRepo(t)
	var out, errout bytes.Buffer
	if code := Run([]string{"search", "--query", "a", "--git", root}, &out, &errout); code != 0 {
		t.Fatalf("search --git: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "git") {
		t.Fatalf("expected a git note: %s", out.String())
	}
	// A zero git weight disables the nudge and reports no usable history.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"search", "--query", "a", "--git", "--git-weight", "0", root}, &out, &errout); code != 0 {
		t.Fatalf("search --git-weight 0: %d %s", code, errout.String())
	}
	// A missing directory fails to build the index.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"search", "--query", "a", filepath.Join(root, "missing")}, &out, &errout); code != 1 {
		t.Fatalf("search missing dir should be 1, got %d %s", code, errout.String())
	}
}

func TestPackBranches(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc main(){}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	if code := Run([]string{"pack", root}, &out, &errout); code != 0 {
		t.Fatalf("pack: %d %s", code, errout.String())
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"pack", filepath.Join(root, "missing")}, &out, &errout); code != 1 {
		t.Fatalf("pack missing dir should be 1, got %d %s", code, errout.String())
	}
}

func TestHistoryWithoutCacheWritesFile(t *testing.T) {
	root := initGitRepo(t)
	var out, errout bytes.Buffer
	if code := Run([]string{"history", root}, &out, &errout); code != 0 {
		t.Fatalf("history: %d %s", code, errout.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".ai-context", "cache", "githistory.json")); err != nil {
		t.Fatalf("history cache not written: %v", err)
	}
}

func TestHistoryTextUnknownCreated(t *testing.T) {
	var b strings.Builder
	historyText(&b, &githistory.History{
		Available: true, Branch: "main", Head: "abcdef0123456789", Commits: 1, Authors: 1,
		Files: []githistory.FileInfo{{Path: "a.go", Status: "tracked", Modified: "2020-01-02", Commits: 1}},
	})
	if !strings.Contains(b.String(), "created=unknown") {
		t.Fatalf("expected an unknown created date: %s", b.String())
	}
}

// ---- subagents --------------------------------------------------------------

func TestSubagentsInstallDryRunAndUser(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{"subagents", "install", "--agent", "claude", "--dry-run", root}, &out, &errout); code != 0 {
		t.Fatalf("subagents install --dry-run: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), `"status": "planned"`) {
		t.Fatalf("expected a planned status: %s", out.String())
	}
	t.Setenv("HOME", t.TempDir())
	out.Reset()
	errout.Reset()
	if code := Run([]string{"subagents", "install", "--agent", "claude", "--scope", "user"}, &out, &errout); code != 0 {
		t.Fatalf("subagents install user scope: %d %s", code, errout.String())
	}
}

// ---- serve ------------------------------------------------------------------

func TestServePortInUseFails(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{"serve", "--port", strconv.Itoa(port), "--store", filepath.Join(root, "s.db"), root}, &out, &errout); code != 1 {
		t.Fatalf("serve on a busy port should be 1, got %d %s", code, errout.String())
	}
}

// ---- rag error branches -----------------------------------------------------

func TestRAGJiraOpenRAGError(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"fields": map[string]any{
				"summary": "S", "description": "d",
				"issuetype": map[string]any{"name": "Task"},
				"status":    map[string]any{"name": "Open"},
			},
		})
	}))
	defer api.Close()
	var out, errout bytes.Buffer
	// A directory as the store path makes openRAG fail.
	if code := Run([]string{
		"rag", "jira", "--key", "P-1", "--base-url", api.URL, "--token", "t",
		"--store", t.TempDir(),
	}, &out, &errout); code != 1 {
		t.Fatalf("rag jira with a bad store should be 1, got %d %s", code, errout.String())
	}
}

func TestRAGConfluenceOpenRAGError(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"title": "T",
			"body":  map[string]any{"storage": map[string]any{"value": "<p>x</p>"}},
		})
	}))
	defer api.Close()
	var out, errout bytes.Buffer
	if code := Run([]string{
		"rag", "confluence", "--id", "9", "--base-url", api.URL, "--token", "t",
		"--store", t.TempDir(),
	}, &out, &errout); code != 1 {
		t.Fatalf("rag confluence with a bad store should be 1, got %d %s", code, errout.String())
	}
}

func TestRAGTicketFetchErrorAndBadStore(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer api.Close()
	var out, errout bytes.Buffer
	if code := Run([]string{
		"rag", "github", "--ref", "o/r#1", "--token", "t", "--base-url", api.URL,
		"--store", filepath.Join(t.TempDir(), "x.db"),
	}, &out, &errout); code != 1 {
		t.Fatalf("rag github fetch error should be 1, got %d %s", code, errout.String())
	}

	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"number": 1, "title": "T", "body": "b", "state": "open",
			"html_url": "https://github.com/o/r/issues/1",
			"labels":   []map[string]string{},
		})
	}))
	defer ok.Close()
	out.Reset()
	errout.Reset()
	if code := Run([]string{
		"rag", "github", "--ref", "o/r#1", "--token", "t", "--base-url", ok.URL,
		"--store", t.TempDir(),
	}, &out, &errout); code != 1 {
		t.Fatalf("rag github with a bad store should be 1, got %d %s", code, errout.String())
	}
}

func TestRAGUploadSuccess(t *testing.T) {
	ollama := stubOllama(t)
	defer ollama.Close()
	root := t.TempDir()
	file := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(file, []byte("hello world\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	if code := Run([]string{
		"rag", "upload", "--file", file,
		"--store", filepath.Join(root, "u.db"), "--ollama", ollama.URL,
	}, &out, &errout); code != 0 {
		t.Fatalf("rag upload: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "Indexed") {
		t.Fatalf("unexpected output: %s", out.String())
	}
}

func TestRAGUploadBadStore(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(file, []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	// A directory as the store path makes openRAG fail.
	if code := Run([]string{
		"rag", "upload", "--file", file, "--store", t.TempDir(),
	}, &out, &errout); code != 1 {
		t.Fatalf("rag upload with a bad store should be 1, got %d %s", code, errout.String())
	}
}
