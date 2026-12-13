package repository

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestScanInventoryAndExclusions(t *testing.T) {
	root := t.TempDir()
	for p, content := range map[string]string{"src/main.go": "package main\n", "package.json": "{}", ".git/config": "hidden", ".ai-context/old.json": "hidden"} {
		path := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	inv, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.Files) != 2 {
		t.Fatalf("unexpected entries: %+v", inv.Files)
	}
	if inv.Files[0].Path != "package.json" || inv.Files[0].Manifest != "npm-compatible" || inv.Files[1].Language != "Go" {
		t.Fatalf("bad detection: %+v", inv.Files)
	}
	hash := sha256.Sum256([]byte("package main\n"))
	if inv.Files[1].SHA256 != fmt.Sprintf("%x", hash) {
		t.Fatal("wrong hash")
	}
	again, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(inv, again) {
		t.Fatal("inventory is not deterministic")
	}
}

func TestScanSymlinksNotFollowed(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "private"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	inv, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.Files) != 1 || inv.Files[0].Kind != "symlink" || inv.Files[0].SHA256 != "" {
		t.Fatalf("unexpected result: %+v", inv.Files)
	}
}

func TestScanInvalidRoot(t *testing.T) {
	if _, err := Scan(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected error")
	}
}

// TestScanHashingResolvesThroughRoot is a regression test for the symlink-TOCTOU
// hardening: files are hashed through an os.Root handle, and a symlink that
// points outside the tree is recorded but never followed, so its target's
// content can never be read or hashed.
func TestScanHashingResolvesThroughRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "real.txt"), []byte("inside"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secret, []byte("top secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(root, "escape.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	inv, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]File{}
	for _, f := range inv.Files {
		byPath[f.Path] = f
	}
	real, ok := byPath["real.txt"]
	if !ok || real.Kind != "file" || real.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte("inside"))) {
		t.Fatalf("regular file not hashed through the root handle: %+v", real)
	}
	esc, ok := byPath["escape.txt"]
	if !ok || esc.Kind != "symlink" || esc.SHA256 != "" {
		t.Fatalf("escaping symlink must be recorded, never followed or hashed: %+v", esc)
	}
}
