package githistory

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func runGit(t *testing.T, root string, args ...string) {
	t.Helper()
	full := append([]string{"-C", root}, args...)
	cmd := exec.Command("git", full...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+root, "GIT_AUTHOR_DATE=2020-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2020-01-01T00:00:00Z")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func write(t *testing.T, root, name, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func setupRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	runGit(t, root, "init", "-q")
	runGit(t, root, "config", "user.email", "t@example.com")
	runGit(t, root, "config", "user.name", "Tester")
	runGit(t, root, "config", "commit.gpgsign", "false")
	return root
}

func find(t *testing.T, h *History, path string) FileInfo {
	t.Helper()
	for _, f := range h.Files {
		if f.Path == path {
			return f
		}
	}
	t.Fatalf("missing %s in %+v", path, h.Files)
	return FileInfo{}
}

func TestReadTracksCreationChangeAndDeletion(t *testing.T) {
	root := setupRepo(t)
	write(t, root, "app/a.go", "package a\n")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "first")
	write(t, root, "app/b.go", "package b\n")
	write(t, root, "app/a.go", "package a\n// changed\n")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "second")
	runGit(t, root, "rm", "-q", "app/b.go")
	runGit(t, root, "commit", "-q", "-m", "third")

	h, err := Read(root, Options{Cache: filepath.Join(root, "cache", "h.json")})
	if err != nil {
		t.Fatal(err)
	}
	if !h.Available || h.Commits != 3 || h.Authors != 1 {
		t.Fatalf("summary wrong: %+v", h)
	}
	a := find(t, h, "app/a.go")
	if a.Status != "tracked" || a.Commits != 2 || a.CreatedCommit == "" || a.ModifiedCommit == "" || a.CreatedCommit == a.ModifiedCommit {
		t.Fatalf("a.go wrong: %+v", a)
	}
	b := find(t, h, "app/b.go")
	if b.Status != "deleted" {
		t.Fatalf("b.go should be deleted: %+v", b)
	}
}

func TestReadReportsUncommittedChange(t *testing.T) {
	root := setupRepo(t)
	write(t, root, "app/a.go", "package a\n")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "first")
	write(t, root, "app/a.go", "package a\n// dirty\n")
	h, err := Read(root, Options{Cache: filepath.Join(root, "cache", "h.json")})
	if err != nil {
		t.Fatal(err)
	}
	if got := find(t, h, "app/a.go").Status; got != "modified" {
		t.Fatalf("expected modified, got %q", got)
	}
}

func TestNotARepositoryIsNotAnError(t *testing.T) {
	h, err := Read(t.TempDir(), Options{Cache: filepath.Join(t.TempDir(), "h.json")})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if h.Available || h.Reason == "" {
		t.Fatalf("expected unavailable with a reason: %+v", h)
	}
}

func TestCacheReusesHeadAndInvalidatesBounds(t *testing.T) {
	root := setupRepo(t)
	write(t, root, "app/a.go", "package a\n")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "first")
	cache := filepath.Join(root, "cache", "h.json")
	first, err := Read(root, Options{Cache: cache, MaxCommits: 100})
	if err != nil {
		t.Fatal(err)
	}
	if err = Save(first, cache); err != nil {
		t.Fatal(err)
	}
	second, err := Read(root, Options{Cache: cache, MaxCommits: 100})
	if err != nil {
		t.Fatal(err)
	}
	if !second.CacheHit {
		t.Fatal("expected a cache hit for the same HEAD")
	}
	third, err := Read(root, Options{Cache: cache, MaxCommits: 50})
	if err != nil {
		t.Fatal(err)
	}
	if third.CacheHit {
		t.Fatal("different bounds should rebuild, not reuse")
	}
}

func TestWeightsBoostRecentAndDampDeleted(t *testing.T) {
	h := &History{
		Available: true,
		Files: []FileInfo{
			{Path: "recent.go", Modified: "2026-01-01T00:00:00Z", Status: "tracked"},
			{Path: "old.go", Modified: "2025-01-01T00:00:00Z", Status: "tracked"},
			{Path: "gone.go", Status: "deleted"},
		},
	}
	w := h.Weights(0.5)
	if len(w) != 3 {
		t.Fatalf("expected a weight for every file: %+v", w)
	}
	if w["recent.go"] <= w["old.go"] {
		t.Fatalf("the recently changed file should outrank the older one: %+v", w)
	}
	if w["recent.go"] > 1.5+1e-9 {
		t.Fatalf("the boost must stay bounded: %v", w["recent.go"])
	}
	if w["gone.go"] >= 1 {
		t.Fatalf("a deleted file should be damped: %v", w["gone.go"])
	}
	if got := h.Weights(0); got != nil {
		t.Fatalf("zero strength should disable the signal: %+v", got)
	}
	if got := (&History{Available: false}).Weights(0.5); got != nil {
		t.Fatalf("unavailable history should yield no signal: %+v", got)
	}
}

func TestLoadRejectsWrongSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.json")
	if err := os.WriteFile(path, []byte(`{"schema":99,"method":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected an incompatible schema error")
	}
}
