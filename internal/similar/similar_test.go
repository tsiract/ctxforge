package similar

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, root, name, body string) string {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestQueryRanksRelatedFileFirst(t *testing.T) {
	root := t.TempDir()
	write(t, root, "auth/token.go", "func RefreshToken(token string) error {\n\t// refresh the access token before it expires\n\treturn nil\n}\n")
	write(t, root, "ui/button.ts", "export function Button() {\n\t// a blue button click handler\n\treturn null\n}\n")
	write(t, root, "docs/notes.md", "# Notes\n\nLicence and release notes for the project.\n")
	ix, err := Build(root, Options{Cache: filepath.Join(root, ".ai-context", "cache", "similar.json")})
	if err != nil {
		t.Fatal(err)
	}
	if ix.Stats.Indexed != 3 {
		t.Fatalf("expected three indexed files, got %+v", ix.Stats)
	}
	hits := ix.Query("refresh the access token expiry", 3)
	if len(hits) == 0 {
		t.Fatal("expected at least one hit")
	}
	if hits[0].Path != "auth/token.go" {
		t.Fatalf("expected auth/token.go first, got %+v", hits)
	}
	if hits[0].Score <= 0 || hits[0].Score > 1 {
		t.Fatalf("score out of range: %v", hits[0].Score)
	}
}

func TestCacheReusesUnchangedFilesAndRebuildsChanged(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", "package a\n\nfunc Alpha() int { return 1 }\n")
	write(t, root, "b.go", "package b\n\nfunc Beta() int { return 2 }\n")
	cache := filepath.Join(root, "cache", "index.json")
	first, err := Build(root, Options{Cache: cache})
	if err != nil {
		t.Fatal(err)
	}
	if first.Stats.Indexed != 2 {
		t.Fatalf("first build should index both files: %+v", first.Stats)
	}
	if err = Save(first, cache); err != nil {
		t.Fatal(err)
	}
	second, err := Build(root, Options{Cache: cache})
	if err != nil {
		t.Fatal(err)
	}
	if second.Stats.Reused != 2 || second.Stats.Indexed != 0 {
		t.Fatalf("expected a full cache hit, got %+v", second.Stats)
	}
	time.Sleep(10 * time.Millisecond)
	write(t, root, "b.go", "package b\n\nfunc Gamma() int { return 3 }\nvar Changed = true\n")
	third, err := Build(root, Options{Cache: cache})
	if err != nil {
		t.Fatal(err)
	}
	if third.Stats.Indexed != 1 || third.Stats.Reused != 1 {
		t.Fatalf("expected one rebuilt file, got %+v", third.Stats)
	}
}

func TestLoadRejectsWrongSchema(t *testing.T) {
	root := t.TempDir()
	path := write(t, root, "bad.json", `{"schema":99,"dim":1,"files":[]}`)
	if _, err := Load(path); err == nil {
		t.Fatal("expected an incompatible schema error")
	}
}

func TestSkipRulesIgnoreDependenciesAndCache(t *testing.T) {
	root := t.TempDir()
	write(t, root, "src/app.ts", "export const app = 1\n")
	write(t, root, "node_modules/pkg/index.js", "module.exports = 1\n")
	write(t, root, ".ai-context/cache/similar.json", "{}")
	paths, err := Files(root, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || paths[0] != "src/app.ts" {
		t.Fatalf("expected only src/app.ts, got %v", paths)
	}
}

func TestConceptLexiconMatchesSynonyms(t *testing.T) {
	root := t.TempDir()
	write(t, root, "session/handler.go", "package session\n\nfunc Login(w http.ResponseWriter) error {\n\t// start the user session and cookie\n\treturn nil\n}\n")
	write(t, root, "ui/widget.ts", "export function Widget() {\n\t// paint a rounded rectangle\n\treturn null\n}\n")
	ix, err := Build(root, Options{Cache: filepath.Join(root, "cache", "index.json")})
	if err != nil {
		t.Fatal(err)
	}
	// "auth" appears in no file, but shares a concept with login/session/cookie.
	hits := ix.Query("authentication", 3)
	if len(hits) == 0 || hits[0].Path != "session/handler.go" {
		t.Fatalf("semantic synonym match failed: %+v", hits)
	}
}

func TestBoostRescalesAndResorts(t *testing.T) {
	hits := []Hit{
		{Path: "a.go", Score: 0.9},
		{Path: "b.go", Score: 0.5},
		{Path: "c.go", Score: 0.4},
	}
	boosted := Boost(hits, func(p string) float64 {
		switch p {
		case "b.go":
			return 2.5 // promote above a.go
		case "a.go":
			return 0.5 // damp
		default:
			return 1
		}
	})
	if boosted[0].Path != "b.go" {
		t.Fatalf("expected b.go first, got %+v", boosted)
	}
	if hits[0].Path != "a.go" || hits[0].Score != 0.9 {
		t.Fatalf("Boost mutated its input: %+v", hits)
	}
	if got := Boost(hits, nil); len(got) != 3 || got[0].Path != "a.go" {
		t.Fatalf("nil factor should be a no-op: %+v", got)
	}
}

func TestConceptLexiconFoldsPlurals(t *testing.T) {
	if len(conceptTokens("caches")) == 0 {
		t.Fatal("expected a concept for the plural caches")
	}
	if len(conceptTokens("kubernetes")) == 0 {
		t.Fatal("expected a concept for kubernetes")
	}
	if len(conceptTokens("zzzznonsense")) != 0 {
		t.Fatal("unknown word should map to no concept")
	}
}
