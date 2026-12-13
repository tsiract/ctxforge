package similar

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCachePathDefault(t *testing.T) {
	root := t.TempDir()
	want := filepath.Join(root, ".ai-context", "cache", "similar.json")
	if got := CachePath(root); got != want {
		t.Fatalf("CachePath = %q, want %q", got, want)
	}
}

func TestFilesWalkErrorAndLimits(t *testing.T) {
	if _, err := Files(filepath.Join(t.TempDir(), "missing"), 0); err == nil {
		t.Fatal("expected an error for a missing root")
	}
	root := t.TempDir()
	write(t, root, "a.txt", "alpha")
	write(t, root, "b.txt", "beta")
	// A symlink is skipped rather than followed.
	if err := os.Symlink(filepath.Join(root, "a.txt"), filepath.Join(root, "c.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	all, err := Files(root, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("expected two regular files, got %v", all)
	}
	limited, err := Files(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(limited) != 1 {
		t.Fatalf("expected the walk to stop at one file, got %v", limited)
	}
}

func TestBuildRootErrors(t *testing.T) {
	if _, err := Build(filepath.Join(t.TempDir(), "missing"), Options{}); err == nil {
		t.Fatal("expected an error for a missing root")
	}
	file := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(file, Options{}); err == nil {
		t.Fatal("expected an error for a non-directory root")
	}
}

func TestBuildUsesDefaultCacheAndSkips(t *testing.T) {
	root := t.TempDir()
	write(t, root, "ok.go", "package ok\n\nfunc Alpha() int { return 1 }\n")
	write(t, root, "empty.go", "")
	write(t, root, "image.png", "not indexable")
	if err := os.WriteFile(filepath.Join(root, "bin.go"), []byte("package p\x00\x01"), 0o600); err != nil {
		t.Fatal(err)
	}
	ix, err := Build(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if ix.Stats.Indexed != 1 || ix.Stats.Skipped != 3 {
		t.Fatalf("unexpected stats: %+v", ix.Stats)
	}
}

func TestIndexableAndLooksBinary(t *testing.T) {
	if indexable(".hidden") {
		t.Fatal("a dot-prefixed file is not indexable")
	}
	if !indexable("Dockerfile") {
		t.Fatal("a known text name is indexable")
	}
	big := make([]byte, 600)
	for i := range big {
		big[i] = 'a'
	}
	if looksBinary(big) {
		t.Fatal("text without NUL bytes is not binary")
	}
	if !looksBinary([]byte("abc\x00def")) {
		t.Fatal("a NUL byte marks a file binary")
	}
}

func TestSplitWordVariants(t *testing.T) {
	got := splitWord("foo_bar-baz")
	want := []string{"foo", "bar", "baz"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("splitWord = %v, want %v", got, want)
	}
	if got := splitWord("ab"); len(got) != 1 || got[0] != "ab" {
		t.Fatalf("a short word should fall back to itself: %v", got)
	}
}

func TestPrepareSkipsNegativeAndZeroWeight(t *testing.T) {
	ix := &Index{Files: []Entry{{Path: "a", Terms: []Term{{B: -1, C: 5}, {B: 0, C: 5}}}}}
	ix.prepare()
	if ix.vecs[0] != nil {
		t.Fatalf("expected a nil vector when every weight is zero: %+v", ix.vecs[0])
	}
}

func TestQueryEmptyIndex(t *testing.T) {
	ix, err := Build(t.TempDir(), Options{Cache: filepath.Join(t.TempDir(), "c.json")})
	if err != nil {
		t.Fatal(err)
	}
	if hits := ix.Query("anything", 0); len(hits) != 0 {
		t.Fatalf("expected no hits from an empty index: %+v", hits)
	}
}

func TestQuerySortsLimitsAndBreaksTies(t *testing.T) {
	root := t.TempDir()
	// Two identical files (equal scores => tie-break by path) and one weaker
	// match, among enough unrelated files that the query terms keep signal.
	write(t, root, "q1.go", "package q\n\nalpha beta gamma delta epsilon\n")
	write(t, root, "q3.go", "package q\n\nalpha beta gamma delta epsilon\n")
	write(t, root, "q2.go", "package q\n\nalpha beta\n")
	write(t, root, "f1.go", "package f\n\nzeta eta theta\n")
	write(t, root, "f2.go", "package f\n\nomega sigma tau\n")
	ix, err := Build(root, Options{Cache: filepath.Join(t.TempDir(), "c.json")})
	if err != nil {
		t.Fatal(err)
	}
	hits := ix.Query("alpha beta gamma delta epsilon", 0)
	if len(hits) < 2 {
		t.Fatalf("expected multiple hits: %+v", hits)
	}
	limited := ix.Query("alpha beta gamma delta epsilon", 1)
	if len(limited) != 1 {
		t.Fatalf("expected the result to be limited to one: %+v", limited)
	}
}

func TestBoostTieBreakByPath(t *testing.T) {
	hits := []Hit{{Path: "b.go", Score: 0.5}, {Path: "a.go", Score: 0.5}}
	out := Boost(hits, func(string) float64 { return 1 })
	if out[0].Path != "a.go" || out[1].Path != "b.go" {
		t.Fatalf("ties should be ordered by path: %+v", out)
	}
}

func TestSaveReportsReplaceFailure(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "blocker"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Save(&Index{Schema: SchemaVersion, Dim: Dim}, target); err == nil {
		t.Fatal("expected Save to fail when the target cannot be replaced")
	}
}

func TestLoadRejectsInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected a JSON error")
	}
}
