package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/repository"
)

func TestAnalyzeEndToEnd(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.py"), []byte("print('hello')"), 0600); err != nil {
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
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc main() {}\n"), 0600); err != nil {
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
	os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc changed() {}\n"), 0600)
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
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nprintf 'AGENT:%s\\n' \"$@\"\n"), 0700); err != nil {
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
	os.WriteFile(filepath.Join(root, ".claude", "skills", "ctxforge-analyze", "SKILL.md"), []byte("modified"), 0600)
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
	if err := os.WriteFile(filepath.Join(root, "artisan"), []byte("#!/usr/bin/env php\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "composer.json"), []byte(`{"require":{"laravel/framework":"^10.0"}}`), 0600); err != nil {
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
