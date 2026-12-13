package pack

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildUsesDefaultBudget(t *testing.T) {
	root := t.TempDir()
	write(t, root, "README.md", "# Demo\n")
	res, err := Build(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Budget != 200000 {
		t.Fatalf("default budget = %d, want 200000", res.Budget)
	}
}

func TestBuildSkipsNonCandidates(t *testing.T) {
	root := t.TempDir()
	write(t, root, "note.md", "kept\n")
	write(t, root, "empty.md", "")
	write(t, root, "image.png", "not really an image")
	write(t, root, "huge.txt", strings.Repeat("a", (1<<20)+1))
	// A symlink is recorded by the inventory but is not a regular file, so it is
	// skipped rather than read.
	if err := os.Symlink(filepath.Join(root, "note.md"), filepath.Join(root, "link.md")); err != nil {
		t.Skip(err)
	}

	res, err := Build(root, Options{Budget: 100000})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1 || res.Files[0].Path != "note.md" {
		t.Fatalf("expected only note.md to be selected, got %+v", res.Files)
	}
}

func TestBuildSortTieBreaks(t *testing.T) {
	root := t.TempDir()
	// Equal structural score (same depth); ordering must fall back to size and
	// then to path so selection is deterministic.
	names := []string{"a.txt", "b.txt", "c.txt", "d.txt", "e.txt", "f.txt", "g.txt", "h.txt"}
	for i, n := range names {
		size := 10
		if i%2 == 1 {
			size = 20
		}
		write(t, root, n, strings.Repeat("x", size))
	}
	res, err := Build(root, Options{Budget: 100000})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != len(names) {
		t.Fatalf("expected %d files, got %d", len(names), len(res.Files))
	}
	// Smaller files first; within equal size, lexical path order.
	want := []string{"a.txt", "c.txt", "e.txt", "g.txt", "b.txt", "d.txt", "f.txt", "h.txt"}
	for i, w := range want {
		if res.Files[i].Path != w {
			t.Fatalf("position %d = %s, want %s (full order %v)", i, res.Files[i].Path, w, paths(res.Files))
		}
	}
}

func paths(files []Selected) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Path
	}
	return out
}

func TestStructuralScoreBranches(t *testing.T) {
	cases := []struct {
		path string
		why  string
	}{
		{"Makefile", "build or run entry"},
		{"Dockerfile", "build or run entry"},
		{"docker-compose.yml", "build or run entry"},
		{"src/main.go", "possible entry point or route table"},
		{"db/schema.sql", "possible data model"},
		{"internal/migrations/001.go", "possible data model"},
		{"tests/thing_test.go", "possible test"},
		{"spec/thing_spec.rb", "possible test"},
	}
	for _, c := range cases {
		if _, why := structuralScore(c.path); why != c.why {
			t.Errorf("structuralScore(%q) why = %q, want %q", c.path, why, c.why)
		}
	}
	// A dotfile is penalized but still gets a structural position reason.
	score, why := structuralScore(".gitignore")
	if why != "structural position" {
		t.Fatalf("dotfile why = %q", why)
	}
	if score >= 10 {
		t.Fatalf("dotfile score = %v, want a penalty", score)
	}
}

func TestBuildScanError(t *testing.T) {
	// A missing root makes the inventory scan fail before selection.
	if _, err := Build(filepath.Join(t.TempDir(), "absent"), Options{}); err == nil {
		t.Fatal("expected an error scanning a missing root")
	}
}

func TestWriteErrorAndEscapingBranches(t *testing.T) {
	root := t.TempDir()
	// Content with an embedded fence and no trailing newline exercises both the
	// escaping branch and the trailing-newline branch.
	write(t, root, "code.md", "before ```\n\nafter")

	res := Result{
		Root:   root,
		Budget: 100000,
		Files: []Selected{
			// A file that is not on disk is skipped, not fatal.
			{Path: "missing.txt", Why: "structural position", Bytes: 3},
			{Path: "code.md", Why: "project documentation", Bytes: 20},
		},
		Omitted: []string{"big.txt"},
	}
	var buf bytes.Buffer
	if err := Write(&buf, root, res); err != nil {
		t.Fatalf("write: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "'''") {
		t.Fatalf("escaped fence missing from output:\n%s", out)
	}
	if strings.Contains(out, "before ```") {
		t.Fatalf("raw fence was not escaped:\n%s", out)
	}
	if strings.Contains(out, "missing.txt") {
		t.Fatalf("a file that could not be read should not appear:\n%s", out)
	}
	if !strings.Contains(out, "big.txt") {
		t.Fatalf("omitted section missing:\n%s", out)
	}
}
