package cli

import (
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// initMemoryProject prepares an initialized project and one scan, so a memory
// record exists for the share command to read.
func initMemoryProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".ai-context"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	if code := Run([]string{"extract", root}, &out, &errout); code != 0 {
		t.Fatalf("extract: %d %s", code, errout.String())
	}
	return root
}

func TestShareMemoryJSON(t *testing.T) {
	root := initMemoryProject(t)
	var out, errout bytes.Buffer
	if code := Run([]string{"share-memory", "--format", "json", root}, &out, &errout); code != 0 {
		t.Fatalf("%d: %s", code, errout.String())
	}
	var payload map[string]string
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if payload["repo"] != defaultMemoryRepo {
		t.Fatalf("repo = %q, want %q", payload["repo"], defaultMemoryRepo)
	}
	if !strings.HasPrefix(payload["title"], "[memory] ") {
		t.Fatalf("title = %q", payload["title"])
	}
	if !strings.HasPrefix(payload["url"], "https://github.com/"+defaultMemoryRepo+"/issues/new?") {
		t.Fatalf("url = %q", payload["url"])
	}
	// The digest carries the folder name only, never the project path.
	if strings.Contains(payload["body"], root) || strings.Contains(payload["url"], url.QueryEscape(root)) {
		t.Fatalf("digest leaked the project path: %s", payload["body"])
	}
	if !strings.Contains(payload["body"], filepath.Base(root)) {
		t.Fatalf("digest missing the project name: %s", payload["body"])
	}
	if !strings.Contains(payload["body"], "What should ctxforge learn") {
		t.Fatalf("digest missing the prompt section: %s", payload["body"])
	}
}

func TestShareMemoryURLFormat(t *testing.T) {
	root := initMemoryProject(t)
	var out, errout bytes.Buffer
	if code := Run([]string{"share-memory", "--format", "url", "--repo", "acme/fork", root}, &out, &errout); code != 0 {
		t.Fatalf("%d: %s", code, errout.String())
	}
	got := strings.TrimSpace(out.String())
	if strings.Contains(got, "\n") {
		t.Fatalf("url format printed more than one line: %q", got)
	}
	u, err := url.Parse(got)
	if err != nil {
		t.Fatalf("bad url %q: %v", got, err)
	}
	if u.Host != "github.com" || u.Path != "/acme/fork/issues/new" {
		t.Fatalf("url points at %q", got)
	}
	q := u.Query()
	if q.Get("title") == "" || q.Get("body") == "" || q.Get("labels") != "memory" {
		t.Fatalf("query not prefilled: %v", q)
	}
}

func TestShareMemoryTextDefault(t *testing.T) {
	root := initMemoryProject(t)
	var out, errout bytes.Buffer
	if code := Run([]string{"share-memory", root}, &out, &errout); code != 0 {
		t.Fatalf("%d: %s", code, errout.String())
	}
	s := out.String()
	if !strings.Contains(s, "ctxforge memory digest for") {
		t.Fatalf("text output missing the digest header: %q", s)
	}
	if !strings.Contains(s, "https://github.com/"+defaultMemoryRepo+"/issues/new?") {
		t.Fatalf("text output missing the share URL: %q", s)
	}
}

func TestShareMemoryErrors(t *testing.T) {
	// A project with no memory record.
	var out, errout bytes.Buffer
	empty := t.TempDir()
	if code := Run([]string{"share-memory", empty}, &out, &errout); code != 1 {
		t.Fatalf("missing memory should be 1, got %d", code)
	}
	if !strings.Contains(errout.String(), "no memory") {
		t.Fatalf("errout = %q", errout.String())
	}

	root := initMemoryProject(t)
	out.Reset()
	errout.Reset()
	if code := Run([]string{"share-memory", "--repo", "not-a-repo", root}, &out, &errout); code != 2 {
		t.Fatalf("bad repo should be 2, got %d", code)
	}
	out.Reset()
	errout.Reset()
	if code := Run([]string{"share-memory", "--format", "yaml", root}, &out, &errout); code != 2 {
		t.Fatalf("bad format should be 2, got %d", code)
	}
}

// TestExtractNoMemorySkipsRecord proves an explicit opt-out writes nothing.
func TestExtractNoMemorySkipsRecord(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".ai-context"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	if code := Run([]string{"extract", "--no-memory", root}, &out, &errout); code != 0 {
		t.Fatalf("%d: %s", code, errout.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".ai-context", "memory.json")); !os.IsNotExist(err) {
		t.Fatalf("--no-memory still wrote a memory record: %v", err)
	}
}
