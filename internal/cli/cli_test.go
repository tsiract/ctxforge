package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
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
	if code := Run([]string{"analyze", root}, &out, &errout); code != 0 {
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
	if code := Run([]string{"analyze", "--output", dest, root}, &out, &errout); code != 0 {
		t.Fatalf("%d: %s", code, errout.String())
	}
	before, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{"analyze", "--output", dest, root}, &out, &errout); code != 1 {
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
	if code := Run([]string{"analyze", "a", "b"}, &out, &errout); code != 2 {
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
	if code := Run([]string{"analyze", "--output", filepath.Join(link, "x"), root}, &out, &errout); code != 1 {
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
	if c := Run([]string{"analyze", "--output", snapshot, root}, &out, &errout); c != 0 {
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
