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
