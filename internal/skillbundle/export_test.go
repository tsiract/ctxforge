package skillbundle

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/skills"
)

func TestArchiveDeterministicAndComplete(t *testing.T) {
	a, err := Archive()
	if err != nil {
		t.Fatal(err)
	}
	b, err := Archive()
	if err != nil || !bytes.Equal(a, b) {
		t.Fatal("archive is not deterministic")
	}
	z, err := zip.NewReader(bytes.NewReader(a), int64(len(a)))
	if err != nil {
		t.Fatal(err)
	}
	files, err := skills.Files()
	if err != nil {
		t.Fatal(err)
	}
	if len(z.File) != len(files) {
		t.Fatal("incomplete archive")
	}
	for _, f := range z.File {
		if !strings.HasPrefix(f.Name, Slug+"/") {
			t.Fatalf("unsafe path %s", f.Name)
		}
		name := strings.TrimPrefix(f.Name, Slug+"/")
		expected, ok := files[name]
		if !ok {
			t.Fatalf("unexpected %s", name)
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(r)
		r.Close()
		if err != nil || !bytes.Equal(content, expected) {
			t.Fatalf("mismatch %s", name)
		}
	}
}

func TestWriteDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "skill.zip")
	hash, err := Write(path)
	if err != nil || len(hash) != 64 {
		t.Fatalf("%s %v", hash, err)
	}
	before, _ := os.ReadFile(path)
	if _, err = Write(path); err == nil {
		t.Fatal("expected conflict")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("changed existing file")
	}
	if _, err = Write(filepath.Join(dir, "skill.txt")); err == nil {
		t.Fatal("invalid suffix")
	}
}

func TestSymlinkParentRejected(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "link")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Skip(err)
	}
	if _, err := Write(filepath.Join(link, "skill.zip")); err == nil {
		t.Fatal("accepted symlink parent")
	}
}
