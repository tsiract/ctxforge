package githistory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCachePathDefault(t *testing.T) {
	root := t.TempDir()
	want := filepath.Join(root, ".ai-context", "cache", "githistory.json")
	if got := CachePath(root); got != want {
		t.Fatalf("CachePath = %q, want %q", got, want)
	}
}

func TestReadEmptyRepositoryHasNoCommit(t *testing.T) {
	root := setupRepo(t)
	h, err := Read(root, Options{Cache: filepath.Join(t.TempDir(), "h.json")})
	if err != nil {
		t.Fatal(err)
	}
	if h.Available || !strings.Contains(h.Reason, "no commit yet") {
		t.Fatalf("expected a no-commit reason: %+v", h)
	}
}

func TestReadUsesDefaultCachePath(t *testing.T) {
	root := setupRepo(t)
	write(t, root, "a.go", "package a\n")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "first")
	// No Cache option: the default path under the root is used.
	if _, err := Read(root, Options{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(CachePath(root)); err == nil {
		// Read never writes the cache; presence would mean an unexpected side effect.
		t.Fatal("Read must not write the default cache file")
	}
}

func TestReadShallowCloneAddsLimitation(t *testing.T) {
	root := setupRepo(t)
	write(t, root, "a.go", "package a\n")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "first")
	if err := os.WriteFile(filepath.Join(root, ".git", "shallow"), []byte("deadbeef\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := Read(root, Options{Cache: filepath.Join(t.TempDir(), "h.json")})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(h.Limitations, " ")
	if !strings.Contains(joined, "shallow clone") {
		t.Fatalf("expected a shallow-clone limitation: %+v", h.Limitations)
	}
}

func TestReadTruncatesAndListsUntrackedWindowFiles(t *testing.T) {
	root := setupRepo(t)
	write(t, root, "old.go", "package a\n")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "first")
	write(t, root, "new.go", "package a\n")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "second")
	// A one-commit window sees only the newest commit; old.go is still in the
	// current tree, so it must be listed with no walked history.
	h, err := Read(root, Options{Cache: filepath.Join(t.TempDir(), "h.json"), MaxCommits: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !h.Truncated || h.Commits != 1 {
		t.Fatalf("expected a truncated single-commit walk: %+v", h)
	}
	old := find(t, h, "old.go")
	if old.Commits != 0 {
		t.Fatalf("old.go should carry no walked history: %+v", old)
	}
}

func TestReadTruncatesFilesBeyondMaxFiles(t *testing.T) {
	root := setupRepo(t)
	write(t, root, "a.go", "package a\n")
	write(t, root, "b.go", "package a\n")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "first")
	h, err := Read(root, Options{Cache: filepath.Join(t.TempDir(), "h.json"), MaxFiles: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !h.Truncated || len(h.Files) != 1 {
		t.Fatalf("expected one file and truncation: %+v", h)
	}
}

func TestWeightsSkipsUnparseableModified(t *testing.T) {
	h := &History{Available: true, Files: []FileInfo{{Path: "a.go", Modified: "not-a-time"}}}
	w := h.Weights(0.5)
	if w["a.go"] != 1 {
		t.Fatalf("an unparseable timestamp should leave a neutral weight: %+v", w)
	}
}

func TestSaveReportsReplaceFailure(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	// A non-empty directory cannot be replaced by a rename.
	if err := os.WriteFile(filepath.Join(target, "blocker"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Save(&History{Schema: SchemaVersion, Method: Method}, target); err == nil {
		t.Fatal("expected Save to fail when the target cannot be replaced")
	}
}

func TestLoadRejectsInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected a JSON error")
	}
}
