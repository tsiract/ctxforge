package repository

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

func TestIsTextual(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"main.go", true},
		{"README.md", true},
		{"MAIN.GO", true},
		{"Dockerfile", true},
		{".env", true},
		{".gitignore", false},
		{".hidden.md", false},
		{"image.png", false},
		{"archive.zip", false},
	}
	for _, c := range cases {
		if got := IsTextual(c.path); got != c.want {
			t.Errorf("IsTextual(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestScanMaxFilesTruncates(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.go", "b.go", "c.go", "d.go"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("package p\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	inv, err := ScanWith(root, ScanOptions{SkipHash: true, MaxFiles: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.Files) != 2 {
		t.Fatalf("files = %d, want 2", len(inv.Files))
	}
	for _, f := range inv.Files {
		if f.SHA256 != "" {
			t.Fatalf("SkipHash ignored: %+v", f)
		}
	}
}

func TestScanRootIsFile(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Scan(file); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("expected not-a-directory error, got %v", err)
	}
}

func TestScanRecordsSpecialFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fifos are Unix-only")
	}
	root := t.TempDir()
	fifo := filepath.Join(root, "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo unavailable: %v", err)
	}
	inv, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.Files) != 1 || inv.Files[0].Kind != "special" {
		t.Fatalf("expected a special entry, got %+v", inv.Files)
	}
}

func TestGitCommitRejectsUnexpectedOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake git script is a POSIX shell script")
	}
	cases := []string{"short", strings.Repeat("z", 40)}
	for _, out := range cases {
		root := t.TempDir()
		fake := t.TempDir()
		script := "#!/bin/sh\necho " + out + "\n"
		if err := os.WriteFile(filepath.Join(fake, "git"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", fake)
		inv, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if inv.Git.Status != "unavailable" {
			t.Fatalf("output %q: expected unavailable, got %+v", out, inv.Git)
		}
	}
}

func TestGitCommitAvailable(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=ctxforge", "GIT_AUTHOR_EMAIL=ctxforge@example.org",
			"GIT_COMMITTER_NAME=ctxforge", "GIT_COMMITTER_EMAIL=ctxforge@example.org")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run("init", "-q")
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("add", "a.txt")
	run("commit", "-q", "-m", "initial")
	inv, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Git.Status != "available" || len(inv.Git.Commit) != 40 {
		t.Fatalf("unexpected git metadata: %+v", inv.Git)
	}
}
