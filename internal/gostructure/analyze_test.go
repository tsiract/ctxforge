package gostructure

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/repository"
)

func TestGoDeclarationsAndEvidence(t *testing.T) {
	root := filepath.Join("testdata", "project")
	inv, err := repository.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Analyze(root, inv)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Issues) != 0 {
		t.Fatalf("issues: %+v", r.Issues)
	}
	if len(r.Symbols) != 5 || len(r.Imports) != 2 {
		t.Fatalf("symbols %+v imports %+v", r.Symbols, r.Imports)
	}
	for _, s := range r.Symbols {
		if s.Evidence.SHA256 == "" || s.Evidence.Line == 0 || s.Classification != "observed" || s.ID == "" {
			t.Fatalf("missing provenance: %+v", s)
		}
		if s.Name == "Start" && (s.Kind != "method" || s.Receiver != "*Worker") {
			t.Fatalf("bad method: %+v", s)
		}
	}
	if r.Imports[1].Path != "example.org/service" || r.Imports[1].Alias != "alias" {
		t.Fatalf("imports: %+v", r.Imports)
	}
	again, err := Analyze(root, inv)
	if err != nil || r.Symbols[0].ID != again.Symbols[0].ID {
		t.Fatal("unstable identifier")
	}
}

func TestChangedFileRejected(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "x.go")
	_ = os.WriteFile(path, []byte("package p\n"), 0o600)
	inv, err := repository.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(path, []byte("package q\n"), 0o600)
	if _, err = Analyze(root, inv); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatal("expected changed-file error")
	}
}

func TestOversizedAndUnsafeImports(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "large.go"), make([]byte, maxSourceBytes+1), 0o600)
	_ = os.WriteFile(filepath.Join(root, "unsafe.go"), []byte("package p\nimport \"https://user:password@example.org\"\n"), 0o600)
	inv, err := repository.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Analyze(root, inv)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Issues) != 2 || len(r.Imports) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestInvalidGoSyntaxReported(t *testing.T) {
	root := t.TempDir()
	data, err := os.ReadFile(filepath.Join("testdata", "project", "pkg", "broken.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "broken.go"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	inv, err := repository.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Analyze(root, inv)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Issues) != 1 || r.Issues[0].Reason != "invalid Go syntax" {
		t.Fatalf("%+v", r.Issues)
	}
}
