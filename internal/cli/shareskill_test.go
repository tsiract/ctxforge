package cli

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// initSkillProject prepares an initialized project with a memory record so the
// environment block is available to the share command.
func initSkillProject(t *testing.T) string {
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

const validDigest = `{"title":"Laravel queue worker","summary":"A Laravel app runs queued jobs.","details":"Recognize a queue worker by its supervisor config and Horizon markers.","category":"service"}`

// runShareSkill runs share-skill with stdin and a trailing DIRECTORY.
func runShareSkill(t *testing.T, root, stdin string, args ...string) (int, string, string) {
	t.Helper()
	full := append([]string{"share-skill"}, args...)
	full = append(full, root)
	var out, errout bytes.Buffer
	code := RunWithInput(full, strings.NewReader(stdin), &out, &errout)
	return code, out.String(), errout.String()
}

func TestShareSkillJSON(t *testing.T) {
	root := initSkillProject(t)
	code, out, errout := runShareSkill(t, root, validDigest, "--format", "json")
	if code != 0 {
		t.Fatalf("%d: %s", code, errout)
	}
	var payload map[string]string
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if payload["repo"] != defaultSkillRepo {
		t.Fatalf("repo = %q, want %q", payload["repo"], defaultSkillRepo)
	}
	if payload["label"] != skillSharingLabel {
		t.Fatalf("label = %q, want %q", payload["label"], skillSharingLabel)
	}
	if !strings.HasPrefix(payload["url"], "https://github.com/"+defaultSkillRepo+"/issues/new?") {
		t.Fatalf("url = %q", payload["url"])
	}
	if !strings.Contains(payload["body"], "Recognize a queue worker") {
		t.Fatalf("body missing the digest details: %s", payload["body"])
	}
	if !strings.Contains(payload["body"], "Environment") {
		t.Fatalf("body missing the environment block: %s", payload["body"])
	}
	// The digest carries the folder name only, never the project path.
	if strings.Contains(payload["body"], root) || strings.Contains(payload["url"], url.QueryEscape(root)) {
		t.Fatalf("digest leaked the project path: %s", payload["body"])
	}
}

func TestShareSkillURLFormat(t *testing.T) {
	root := initSkillProject(t)
	code, out, errout := runShareSkill(t, root, validDigest, "--format", "url", "--repo", "acme/fork")
	if code != 0 {
		t.Fatalf("%d: %s", code, errout)
	}
	got := strings.TrimSpace(out)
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
	if q.Get("title") == "" || q.Get("body") == "" || q.Get("labels") != skillSharingLabel {
		t.Fatalf("query not prefilled: %v", q)
	}
}

func TestShareSkillTextDefault(t *testing.T) {
	root := initSkillProject(t)
	code, out, errout := runShareSkill(t, root, validDigest)
	if code != 0 {
		t.Fatalf("%d: %s", code, errout)
	}
	if !strings.Contains(out, "ctxforge skill digest") {
		t.Fatalf("text output missing the digest header: %q", out)
	}
	if !strings.Contains(out, "https://github.com/"+defaultSkillRepo+"/issues/new?") {
		t.Fatalf("text output missing the share URL: %q", out)
	}
}

func TestShareSkillRedaction(t *testing.T) {
	root := initSkillProject(t)
	cases := []struct {
		name   string
		digest string
	}{
		{"machine path", `{"title":"t","summary":"s","details":"found it at /Users/someone/Projects/secret/app.go"}`},
		{"home path", `{"title":"t","summary":"s","details":"lives in ~/code/private"}`},
		{"email", `{"title":"t","summary":"contact dev@example.com","details":"d"}`},
		{"token", `{"title":"t","summary":"s","details":"used ghp_0123456789abcdefghij0123456789"}`},
		{"code fence", "{\"title\":\"t\",\"summary\":\"s\",\"details\":\"```go\\nfunc main() {}\\n```\"}"},
		{"URL", `{"title":"t","summary":"s","details":"see https://internal.example.com/wiki"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errout := runShareSkill(t, root, tc.digest, "--format", "json")
			if code != 1 {
				t.Fatalf("redaction should fail with 1, got %d (out=%q)", code, out)
			}
			if !strings.Contains(errout, "redacted") {
				t.Fatalf("errout = %q", errout)
			}
			if strings.Contains(out, "issues/new") {
				t.Fatalf("a rejected digest still produced a URL: %q", out)
			}
		})
	}
}

func TestShareSkillErrors(t *testing.T) {
	root := initSkillProject(t)
	if code, _, errout := runShareSkill(t, root, ""); code != 2 {
		t.Fatalf("empty stdin should be 2, got %d (%s)", code, errout)
	}
	if code, _, _ := runShareSkill(t, root, "{not json"); code != 1 {
		t.Fatalf("invalid json should be 1, got %d", code)
	}
	if code, _, _ := runShareSkill(t, root, `{"title":"only a title"}`); code != 1 {
		t.Fatalf("missing fields should be 1, got %d", code)
	}
	if code, _, _ := runShareSkill(t, root, validDigest, "--repo", "not-a-repo"); code != 2 {
		t.Fatalf("bad repo should be 2, got %d", code)
	}
	if code, _, _ := runShareSkill(t, root, validDigest, "--format", "yaml"); code != 2 {
		t.Fatalf("bad format should be 2, got %d", code)
	}
}

// TestShareSkillStoresNothing proves the shared digest is never written to the
// user's project: after a run, no file under the root contains the marker.
func TestShareSkillStoresNothing(t *testing.T) {
	root := initSkillProject(t)
	marker := "REDACTION-STORE-MARKER-12345"
	digest := `{"title":"t","summary":"` + marker + `","details":"d"}`
	code, _, errout := runShareSkill(t, root, digest)
	if code != 0 {
		t.Fatalf("%d: %s", code, errout)
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, readErr := os.ReadFile(path) //nolint:gosec // test walks a throwaway t.TempDir tree
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(data), marker) {
			return &storedDigestError{path: path}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("digest was stored on the user's side: %v", err)
	}
}

type storedDigestError struct{ path string }

func (e *storedDigestError) Error() string { return "digest found in " + e.path }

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
