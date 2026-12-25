package subagents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestNativeModelMapping(t *testing.T) {
	cases := []struct{ target, value, want string }{
		{"claude", "small", "haiku"},
		{"claude", "balanced", "sonnet"},
		{"claude", "large", "opus"},
		{"claude", "inherit", ""},
		{"claude", "", ""},
		{"cursor", "balanced", "balanced"},
		{"copilot", "gpt-5", "gpt-5"},
	}
	for _, c := range cases {
		if got := nativeModel(c.target, c.value); got != c.want {
			t.Fatalf("nativeModel(%q,%q) = %q, want %q", c.target, c.value, got, c.want)
		}
	}
}

func TestInstallClaudeWritesNativeFiles(t *testing.T) {
	root := t.TempDir()
	results, sup, err := Install(root, "claude", "project", DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !sup.Native {
		t.Fatal("claude should be native")
	}
	// One file per role, plus the config and the portable contract.
	if len(results) != len(Roles())+2 {
		t.Fatalf("results = %d, want %d", len(results), len(Roles())+2)
	}
	coder := readFile(t, filepath.Join(root, ".claude/agents/coder.md"))
	if !strings.Contains(coder, `model: "haiku"`) {
		t.Fatalf("coder model missing:\n%s", coder)
	}
	if !strings.Contains(coder, "Bash") || !strings.Contains(coder, "Write") {
		t.Fatalf("coder tools missing:\n%s", coder)
	}
	reviewer := readFile(t, filepath.Join(root, ".claude/agents/reviewer.md"))
	if !strings.Contains(reviewer, `model: "sonnet"`) {
		t.Fatalf("reviewer model missing:\n%s", reviewer)
	}
	if strings.Contains(reviewer, "Write") || strings.Contains(reviewer, "Edit") {
		t.Fatalf("reviewer must not have write tools:\n%s", reviewer)
	}
	if doc := readFile(t, PortablePath(root)); !strings.Contains(doc, "ctxforge agent roles") {
		t.Fatal("portable roles document missing")
	}
	if _, err := os.Stat(ConfigPath(root)); err != nil {
		t.Fatalf("config not written: %v", err)
	}
}

func TestInstallTargetFormats(t *testing.T) {
	cases := []struct {
		target string
		dir    string
		suffix string
		checks []string
	}{
		{"cursor", ".cursor/agents", ".md", []string{"readonly:", "is_background:"}},
		{"copilot", ".github/agents", ".agent.md", []string{"name:"}},
		{"gemini", ".gemini/agents", ".md", []string{`kind: "local"`}},
		{"opencode", ".opencode/agents", ".md", []string{`mode: "subagent"`}},
		{"factory", ".factory/droids", ".md", []string{"model:"}},
		{"kilo", ".kilo/agent", ".md", []string{`mode: "subagent"`}},
	}
	for _, c := range cases {
		root := t.TempDir()
		if _, _, err := Install(root, c.target, "project", DefaultConfig()); err != nil {
			t.Fatalf("%s: %v", c.target, err)
		}
		body := readFile(t, filepath.Join(root, c.dir, "coder"+c.suffix))
		for _, want := range c.checks {
			if !strings.Contains(body, want) {
				t.Fatalf("%s coder file missing %q:\n%s", c.target, want, body)
			}
		}
	}
}

func TestInstallCursorReadonlyFollowsWriteCapability(t *testing.T) {
	root := t.TempDir()
	if _, _, err := Install(root, "cursor", "project", DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	coder := readFile(t, filepath.Join(root, ".cursor/agents/coder.md"))
	if !strings.Contains(coder, "readonly: false") {
		t.Fatalf("coder should be writable:\n%s", coder)
	}
	researcher := readFile(t, filepath.Join(root, ".cursor/agents/researcher.md"))
	if !strings.Contains(researcher, "readonly: true") {
		t.Fatalf("researcher should be readonly:\n%s", researcher)
	}
}

func TestInstallPreservesExistingFiles(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".claude/agents/coder.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("hand written\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	results, _, err := Install(root, "claude", "project", DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	var coderStatus string
	for _, r := range results {
		if r.Path == path {
			coderStatus = r.Status
		}
	}
	if coderStatus != "preserved" {
		t.Fatalf("coder status = %q, want preserved", coderStatus)
	}
	if got := readFile(t, path); got != "hand written\n" {
		t.Fatalf("existing file overwritten: %q", got)
	}
}

func TestPlanDoesNotWrite(t *testing.T) {
	root := t.TempDir()
	results, _, err := Plan(root, "claude", "project", DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 {
		t.Fatal("plan returned no results")
	}
	if _, err := os.Stat(filepath.Join(root, ".claude")); !os.IsNotExist(err) {
		t.Fatal("plan must not create files")
	}
}

func TestInstallUserScopeRequiresUserDir(t *testing.T) {
	for _, target := range []string{"copilot", "kilo"} {
		if _, _, err := Install(t.TempDir(), target, "user", DefaultConfig()); err == nil {
			t.Fatalf("%s should reject user scope", target)
		}
	}
}

func TestInstallUserScopeUsesHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	results, _, err := Install(t.TempDir(), "claude", "user", DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 {
		t.Fatal("no results")
	}
	if _, err := os.Stat(filepath.Join(home, ".claude/agents/coder.md")); err != nil {
		t.Fatalf("native file not written under home: %v", err)
	}
}

func TestInstallNonNativeTargetWritesPortableOnly(t *testing.T) {
	root := t.TempDir()
	results, sup, err := Install(root, "codex", "project", DefaultConfig())
	if err != nil {
		t.Fatalf("installing a non-native target must not error: %v", err)
	}
	if sup.Native {
		t.Fatalf("codex should not be native: %+v", sup)
	}
	// The config and the portable contract are the only files written.
	if len(results) != 2 {
		t.Fatalf("results = %+v, want only config and portable contract", results)
	}
	if _, err := os.Stat(ConfigPath(root)); err != nil {
		t.Fatalf("config not written: %v", err)
	}
	if doc := readFile(t, PortablePath(root)); !strings.Contains(doc, "ctxforge agent roles") {
		t.Fatal("portable roles document missing")
	}
}
