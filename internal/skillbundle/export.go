// Package skillbundle exports the locally embedded skill without contacting a network.
package skillbundle

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tsiract/ctxforge/skills"
)

const Slug = "ctxforge-analyze"

// Archive emits a deterministic ZIP rooted at the skill slug.
func Archive() ([]byte, error) {
	files, err := skills.Files()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(files))
	for name := range files {
		if !safePath(name) {
			return nil, fmt.Errorf("invalid bundled path")
		}
		names = append(names, name)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, name := range names {
		h := &zip.FileHeader{Name: Slug + "/" + name, Method: zip.Deflate}
		h.SetMode(0o644)
		f, err := w.CreateHeader(h)
		if err != nil {
			return nil, err
		}
		if _, err = f.Write(files[name]); err != nil {
			return nil, err
		}
	}
	if err = w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func safePath(path string) bool {
	if path == "" || strings.Contains(path, "\\") || strings.HasPrefix(path, "/") {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// Write creates a new archive, never overwriting a destination.
func Write(path string) (string, error) {
	if !strings.EqualFold(filepath.Ext(path), ".zip") {
		return "", fmt.Errorf("output must end in .zip")
	}
	parent := filepath.Dir(path)
	info, err := os.Lstat(parent)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("output parent must be a real directory")
	}
	data, err := Archive()
	if err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	n, writeErr := f.Write(data)
	if writeErr == nil && n != len(data) {
		writeErr = io.ErrShortWrite
	}
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		return "", fmt.Errorf("archive write failed; review partial file %s: %v %v", path, writeErr, closeErr)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
