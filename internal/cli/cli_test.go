package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/repository"
)

func TestAnalyzeEndToEnd(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.py"), []byte("print('hello')"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	if code := Run([]string{"inventory", root}, &out, &errout); code != 0 {
		t.Fatalf("%d: %s", code, errout.String())
	}
	var inv repository.Inventory
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil {
		t.Fatal(err)
	}
	if len(inv.Files) != 1 || inv.Files[0].Language != "Python" {
		t.Fatalf("%+v", inv)
	}
}

func TestOutputDoesNotOverwrite(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(t.TempDir(), "inventory.json")
	var out, errout bytes.Buffer
	if code := Run([]string{"inventory", "--output", dest, root}, &out, &errout); code != 0 {
		t.Fatalf("%d: %s", code, errout.String())
	}
	before, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{"inventory", "--output", dest, root}, &out, &errout); code != 1 {
		t.Fatalf("expected conflict, got %d", code)
	}
	after, _ := os.ReadFile(dest)
	if !bytes.Equal(before, after) {
		t.Fatal("overwrote artifact")
	}
}

func TestUnsupportedAndUsage(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run([]string{"security"}, &out, &errout); code != 2 || !strings.Contains(errout.String(), "unsupported") {
		t.Fatal("expected unsupported error")
	}
	if code := Run([]string{"inventory", "a", "b"}, &out, &errout); code != 2 {
		t.Fatal("expected usage error")
	}
}

func TestOutputSymlinkParentRejected(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Skip(err)
	}
	var out, errout bytes.Buffer
	if code := Run([]string{"inventory", "--output", filepath.Join(link, "x"), root}, &out, &errout); code != 1 {
		t.Fatalf("expected failure: %d", code)
	}
}

func TestSymbolsAndValidate(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot := filepath.Join(t.TempDir(), "inventory.json")
	var out, errout bytes.Buffer
	if c := Run([]string{"inventory", "--output", snapshot, root}, &out, &errout); c != 0 {
		t.Fatalf("%d %s", c, errout.String())
	}
	out.Reset()
	if c := Run([]string{"symbols", root}, &out, &errout); c != 0 || !strings.Contains(out.String(), `"name": "main"`) {
		t.Fatalf("%d %s %s", c, out.String(), errout.String())
	}
	out.Reset()
	if c := Run([]string{"validate", "--inventory", snapshot, root}, &out, &errout); c != 0 || !strings.Contains(out.String(), `"fresh": true`) {
		t.Fatalf("%d %s %s", c, out.String(), errout.String())
	}
	_ = os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc changed() {}\n"), 0o600)
	out.Reset()
	if c := Run([]string{"validate", "--inventory", snapshot, root}, &out, &errout); c != 1 || !strings.Contains(out.String(), `"kind": "modified"`) {
		t.Fatalf("%d %s %s", c, out.String(), errout.String())
	}
}

func TestInitAndInteractiveLaunch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX executable fixture")
	}
	root := t.TempDir()
	bin := t.TempDir()
	fake := filepath.Join(bin, "claude")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nprintf 'AGENT:%s\\n' \"$@\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	var out, errout bytes.Buffer
	if code := RunWithInput([]string{"init", "--agent", "claude", root}, strings.NewReader(""), &out, &errout); code != 0 {
		t.Fatalf("init: %d %s", code, errout.String())
	}
	out.Reset()
	if code := RunWithInput([]string{"analyze", root}, strings.NewReader("claude\nsonnet\nhigh\ny\n"), &out, &errout); code != 0 {
		t.Fatalf("launch: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "AGENT:--effort") || !strings.Contains(out.String(), "AGENT:high") || !strings.Contains(out.String(), "ctxforge-analyze") {
		t.Fatalf("missing arguments: %s", out.String())
	}
	out.Reset()
	if code := RunWithInput([]string{"analyze", "--agent", "claude", root}, strings.NewReader("\n\nn\n"), &out, &errout); code != 1 || strings.Contains(out.String(), "AGENT:") {
		t.Fatalf("consent ignored: %d %s", code, out.String())
	}
}

func TestMultiAgentInstall(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer
	if c := Run([]string{"agents", "install", "--agent", "cursor,kiro", "--dry-run", root}, &out, &errout); c != 0 {
		t.Fatalf("%s", errout.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".cursor")); !os.IsNotExist(err) {
		t.Fatal("dry run wrote files")
	}
	out.Reset()
	if c := Run([]string{"agents", "install", "--agent", "cursor,kiro", root}, &out, &errout); c != 0 {
		t.Fatalf("%d %s %s", c, out.String(), errout.String())
	}
	for _, dir := range []string{".cursor", ".kiro"} {
		if _, err := os.Stat(filepath.Join(root, dir, "skills", "ctxforge-analyze", "SKILL.md")); err != nil {
			t.Fatal(err)
		}
	}
	out.Reset()
	if c := Run([]string{"agents", "inspect", "cursor"}, &out, &errout); c != 0 || !strings.Contains(out.String(), "cursor.com/docs") {
		t.Fatalf("%d %s", c, out.String())
	}
}

func TestAgentsValidation(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer
	if c := Run([]string{"agents", "install", "--agent", "claude", root}, &out, &errout); c != 0 {
		t.Fatal(errout.String())
	}
	out.Reset()
	if c := Run([]string{"agents", "validate", "--agent", "claude", root}, &out, &errout); c != 0 || !strings.Contains(out.String(), "valid managed installation") {
		t.Fatalf("%d %s", c, out.String())
	}
	_ = os.WriteFile(filepath.Join(root, ".claude", "skills", "ctxforge-analyze", "SKILL.md"), []byte("modified"), 0o600)
	out.Reset()
	if c := Run([]string{"agents", "validate", "--agent", "claude", root}, &out, &errout); c != 1 {
		t.Fatal("should detect modified skill")
	}
}

func TestSkillExport(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "skill.zip")
	var out, errout bytes.Buffer
	if code := Run([]string{"skill", "export", "--output", path}, &out, &errout); code != 0 {
		t.Fatalf("%d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), `"sha256"`) {
		t.Fatal("missing checksum")
	}
	if code := Run([]string{"skill", "export", "--output", path}, &out, &errout); code != 1 {
		t.Fatal("expected conflict")
	}
	out.Reset()
	if code := Run([]string{"skill", "inspect", "ctxforge-analyze"}, &out, &errout); code != 0 || !strings.Contains(out.String(), "workflows/documentation-engineering.md") {
		t.Fatalf("%d %s", code, out.String())
	}
}

func TestExtractCommand(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "artisan"), []byte("#!/usr/bin/env php\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "composer.json"), []byte(`{"require":{"laravel/framework":"^10.0"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	if code := Run([]string{"extract", root}, &out, &errout); code != 0 {
		t.Fatalf("%d: %s", code, errout.String())
	}
	if !strings.Contains(out.String(), `"laravel"`) || !strings.Contains(out.String(), `"classification": "observed"`) {
		t.Fatalf("unexpected output: %s", out.String())
	}
	out.Reset()
	if code := Run([]string{"extract", "--tag", "laravel", root}, &out, &errout); code != 0 {
		t.Fatalf("expected tag hit, got %d", code)
	}
	out.Reset()
	if code := Run([]string{"extract", "--tag", "swift", root}, &out, &errout); code != 1 {
		t.Fatalf("expected missing tag exit 1, got %d", code)
	}
	if !strings.Contains(out.String(), `No evidence for tag "swift"`) {
		t.Fatalf("expected tag message, got %s", out.String())
	}
	if code := Run([]string{"extract", "--max-files", "-1", root}, &out, &errout); code != 2 {
		t.Fatalf("expected usage error, got %d", code)
	}
	dest := filepath.Join(t.TempDir(), "facts.json")
	if code := Run([]string{"extract", "--output", dest, root}, &out, &errout); code != 0 {
		t.Fatalf("%d: %s", code, errout.String())
	}
	if code := Run([]string{"extract", "--output", dest, root}, &out, &errout); code != 1 {
		t.Fatalf("expected exclusive create conflict, got %d", code)
	}
}

func TestExtractFormatTextAndDiff(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "artisan"), []byte("#!/usr/bin/env php\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "composer.json"), []byte(`{"require":{"laravel/framework":"^10.0"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer

	// --format text prints a short human summary, not JSON.
	if code := Run([]string{"extract", "--format", "text", root}, &out, &errout); code != 0 {
		t.Fatalf("text: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "purpose:") || !strings.Contains(out.String(), "files scanned:") {
		t.Fatalf("unexpected text summary: %s", out.String())
	}
	if strings.Contains(out.String(), `"classification"`) {
		t.Fatalf("text format leaked JSON: %s", out.String())
	}

	// An unknown format is a usage error.
	out.Reset()
	if code := Run([]string{"extract", "--format", "yaml", root}, &out, &errout); code != 2 {
		t.Fatalf("bad format should be 2, got %d", code)
	}

	// Write a baseline, then diff the same tree against it: no changes.
	factsPath := filepath.Join(t.TempDir(), "facts.json")
	out.Reset()
	errout.Reset()
	if code := Run([]string{"extract", "--output", factsPath, root}, &out, &errout); code != 0 {
		t.Fatalf("baseline: %d %s", code, errout.String())
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"extract", "--diff", factsPath, root}, &out, &errout); code != 0 {
		t.Fatalf("diff: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), `"changes": []`) {
		t.Fatalf("expected an empty change list: %s", out.String())
	}

	// A new document appears in the diff.
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("# App\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"extract", "--diff", factsPath, "--format", "text", root}, &out, &errout); code != 0 {
		t.Fatalf("text diff: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "Facts diff:") || !strings.Contains(out.String(), "README.md") {
		t.Fatalf("expected README.md in the diff: %s", out.String())
	}

	// A missing or malformed diff file is an error.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"extract", "--diff", filepath.Join(t.TempDir(), "absent.json"), root}, &out, &errout); code != 1 {
		t.Fatalf("missing diff file should be 1, got %d", code)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"extract", "--diff", bad, root}, &out, &errout); code != 1 {
		t.Fatalf("malformed diff file should be 1, got %d", code)
	}
}

func TestHistoryCommandOnGitRepo(t *testing.T) {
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
	if code := Run([]string{"history", "--no-cache", root}, &out, &errout); code != 0 {
		t.Fatalf("%d: %s", code, errout.String())
	}
	var h struct {
		Available bool `json:"available"`
		Commits   int  `json:"commits"`
		Files     []struct {
			Path   string `json:"path"`
			Status string `json:"status"`
		} `json:"files"`
	}
	if err := json.Unmarshal(out.Bytes(), &h); err != nil {
		t.Fatal(err)
	}
	if !h.Available || h.Commits != 1 || len(h.Files) != 1 || h.Files[0].Status != "tracked" {
		t.Fatalf("unexpected history: %s", out.String())
	}
}

func TestSearchGitAwareFlag(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+root, "GIT_AUTHOR_DATE=2020-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2020-01-01T00:00:00Z")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "user.email", "t@example.com")
	run("config", "user.name", "Tester")
	run("config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(root, "token.go"), []byte("package auth\n\nfunc RefreshToken() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.md"), []byte("# Notes\n\nunrelated prose\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "first")
	var out, errout bytes.Buffer
	if code := Run([]string{"search", "--query", "refresh token", "--git", "--no-cache", root}, &out, &errout); code != 0 {
		t.Fatalf("search --git: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), `"git":`) || !strings.Contains(out.String(), "token.go") {
		t.Fatalf("expected a git note and the token file: %s", out.String())
	}
}

func TestAgentsLifecycle(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer
	if c := Run([]string{"agents", "install", "--agent", "claude", root}, &out, &errout); c != 0 {
		t.Fatal(errout.String())
	}
	out.Reset()
	ref := filepath.Join(root, ".claude", "skills", "ctxforge-analyze", "references", "01-investigation-and-evidence.md")
	if err := os.Remove(ref); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if c := Run([]string{"agents", "repair", "--agent", "claude", root}, &out, &errout); c != 0 || !strings.Contains(out.String(), "repaired 1") {
		t.Fatalf("%d %s", c, out.String())
	}
	out.Reset()
	if c := Run([]string{"agents", "update", "--agent", "claude", root}, &out, &errout); c != 0 || !strings.Contains(out.String(), `"status": "current"`) {
		t.Fatalf("%d %s", c, out.String())
	}
	out.Reset()
	if c := Run([]string{"agents", "uninstall", "--agent", "claude", root}, &out, &errout); c != 0 || !strings.Contains(out.String(), "uninstalled") {
		t.Fatalf("%d %s", c, out.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "skills", "ctxforge-analyze", "SKILL.md")); !os.IsNotExist(err) {
		t.Fatal("uninstall left the skill file")
	}
	out.Reset()
	if c := Run([]string{"agents", "uninstall", "--agent", "claude", root}, &out, &errout); c != 1 {
		t.Fatal("second uninstall should refuse an unmanaged target")
	}
}

func TestSubagentsInstallAndInspect(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{"subagents", "install", "--agent", "claude", root}, &out, &errout); code != 0 {
		t.Fatalf("install failed: %d: %s", code, errout.String())
	}
	coder := filepath.Join(root, ".claude", "agents", "coder.md")
	if data, err := os.ReadFile(coder); err != nil || !strings.Contains(string(data), `model: "haiku"`) {
		t.Fatalf("coder file missing or wrong model: %v", err)
	}

	out.Reset()
	errout.Reset()
	if code := Run([]string{"subagents", "inspect", "codex"}, &out, &errout); code != 0 {
		t.Fatalf("inspect failed: %d: %s", code, errout.String())
	}
	var sup struct {
		Native bool `json:"native"`
	}
	if err := json.Unmarshal(out.Bytes(), &sup); err != nil {
		t.Fatal(err)
	}
	if sup.Native {
		t.Fatal("codex should not report a native subagent format")
	}
}

func TestIntegrationsInstallAndList(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{"integrations", "install", root}, &out, &errout); code != 0 {
		t.Fatalf("install failed: %d: %s", code, errout.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".ai-context", "integrations", "n8n", "search.workflow.json")); err != nil {
		t.Fatalf("template not written: %v", err)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"integrations", "list"}, &out, &errout); code != 0 {
		t.Fatalf("list failed: %d: %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "nightly-refresh") {
		t.Fatalf("list output missing templates: %s", out.String())
	}
}

func TestSetupIsIdempotentAndInstallsIntegrations(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{"setup", "--agent", "claude", root}, &out, &errout); code != 0 {
		t.Fatalf("setup: %d %s", code, errout.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".ai-context", "setup.json")); err != nil {
		t.Fatalf("setup state missing: %v", err)
	}
	wf := filepath.Join(root, ".ai-context", "integrations", "n8n", "extract.workflow.json")
	first, err := os.ReadFile(wf)
	if err != nil {
		t.Fatalf("workflow template missing: %v", err)
	}
	// A re-run must reuse the recorded agent and preserve an edited file.
	if err := os.WriteFile(wf, append(first, []byte("\n// edited\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"setup", root}, &out, &errout); code != 0 {
		t.Fatalf("setup rerun: %d %s", code, errout.String())
	}
	if !strings.Contains(out.String(), "Reusing agent claude") {
		t.Fatalf("did not reuse the recorded agent: %s", out.String())
	}
	second, err := os.ReadFile(wf)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(second, []byte("// edited")) {
		t.Fatal("setup overwrote an edited workflow")
	}
	// init runs the same steps.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"init", "--agent", "claude", root}, &out, &errout); code != 0 {
		t.Fatalf("init: %d %s", code, errout.String())
	}
}

func TestSetupScaffoldsConfigOnce(t *testing.T) {
	root := t.TempDir()
	var out, errout bytes.Buffer
	if code := Run([]string{"setup", "--agent", "claude", root}, &out, &errout); code != 0 {
		t.Fatalf("setup: %d %s", code, errout.String())
	}
	cfgPath := filepath.Join(root, "ctxforge.config.json")
	envPath := filepath.Join(root, "ctxforge.env")
	cfg, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("ctxforge.config.json not scaffolded: %v", err)
	}
	if !bytes.Contains(cfg, []byte(`"port": 7717`)) {
		t.Fatalf("scaffolded config lacks the default port: %s", cfg)
	}
	if _, err := os.ReadFile(envPath); err != nil {
		t.Fatalf("ctxforge.env not scaffolded: %v", err)
	}
	// A user edit survives a re-run: setup never overwrites a config file.
	edited := []byte("# edited\n")
	if err := os.WriteFile(envPath, edited, 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"setup", root}, &out, &errout); code != 0 {
		t.Fatalf("setup rerun: %d %s", code, errout.String())
	}
	got, err := os.ReadFile(envPath)
	if err != nil || !bytes.Equal(got, edited) {
		t.Fatalf("setup overwrote ctxforge.env: %v %q", err, got)
	}
}

func TestSkillsCommand(t *testing.T) {
	var out, errout bytes.Buffer

	// list prints the external-skill catalog as a JSON array.
	if code := Run([]string{"skills", "list"}, &out, &errout); code != 0 {
		t.Fatalf("list: %d %s", code, errout.String())
	}
	var catalog []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(out.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, o := range catalog {
		if o.ID == "rea" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected rea in the catalog: %s", out.String())
	}

	// inspect prints one option; an unknown id is a usage error.
	out.Reset()
	if code := Run([]string{"skills", "inspect", "rea"}, &out, &errout); code != 0 || !strings.Contains(out.String(), `"id": "rea"`) {
		t.Fatalf("inspect: %d %s", code, out.String())
	}
	out.Reset()
	if code := Run([]string{"skills", "inspect", "does-not-exist"}, &out, &errout); code != 2 {
		t.Fatalf("unknown id should be 2, got %d", code)
	}

	// suggest detects REA for a folder that holds only an artifact.
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "app.dll"), []byte("MZ"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"skills", "suggest", root}, &out, &errout); code != 0 {
		t.Fatalf("suggest: %d %s", code, errout.String())
	}
	var res struct {
		Signals []string `json:"signals"`
		Matches []struct {
			Option struct {
				ID string `json:"id"`
			} `json:"option"`
		} `json:"matches"`
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Matches) == 0 || res.Matches[0].Option.ID != "rea" || len(res.Signals) == 0 {
		t.Fatalf("expected a rea suggestion with signals: %s", out.String())
	}

	// --text prints a short list instead of JSON.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"skills", "suggest", "--text", root}, &out, &errout); code != 0 || !strings.Contains(out.String(), "rea") {
		t.Fatalf("text suggest: %d %s", code, out.String())
	}

	// An unknown subcommand is a usage error.
	out.Reset()
	errout.Reset()
	if code := Run([]string{"skills", "frobnicate"}, &out, &errout); code != 2 {
		t.Fatalf("unknown subcommand should be 2, got %d", code)
	}
}
