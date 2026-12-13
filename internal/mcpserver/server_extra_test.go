package mcpserver

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/store"
)

// newExtraServer builds a server backed by a store seeded with documents. The
// Ollama URL points at an unused loopback port so embedding calls fail fast and
// deterministically when no local model server is running.
func newExtraServer(t *testing.T) *Server {
	t.Helper()
	path := filepath.Join(t.TempDir(), "extra.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	seed := []store.DocumentInfo{
		{
			ID: "gh-1", Source: "https://github.com/o/r/issues/1", Type: "github", CreatedAt: "2026-01-01T00:00:00Z",
			Metadata: map[string]string{"provider": "github", "kind": "epic"},
		},
		{
			ID: "gh-2", Source: "https://github.com/o/r/issues/2", Type: "github", CreatedAt: "2026-01-02T00:00:00Z",
			Metadata: map[string]string{"provider": "github", "kind": "subtask"},
		},
		{
			ID: "gh-3", Source: "https://github.com/o/r/issues/3", Type: "github", CreatedAt: "2026-01-03T00:00:00Z",
			Metadata: map[string]string{"provider": "github", "kind": "not-a-known-kind"},
		},
		{
			ID: "doc-1", Source: "readme.md", Type: "text", CreatedAt: "2026-01-04T00:00:00Z",
		},
	}
	for _, d := range seed {
		if err := st.SaveDocument(d, nil); err != nil {
			t.Fatalf("seed %s: %v", d.ID, err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close seed store: %v", err)
	}

	srv, err := New(Config{StorePath: path, OllamaURL: "http://127.0.0.1:0"})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	return srv
}

// resultText returns the text of the first content block of a tool result.
func resultText(t *testing.T, res map[string]any) string {
	t.Helper()
	content, ok := res["content"].([]map[string]any)
	if !ok || len(content) == 0 {
		t.Fatalf("result has no text content: %#v", res)
	}
	text, _ := content[0]["text"].(string)
	return text
}

func TestExtraToolListDocuments(t *testing.T) {
	srv := newExtraServer(t)
	defer srv.Close()

	res := srv.toolListDocuments()
	if res["isError"] == true {
		t.Fatalf("unexpected error: %#v", res)
	}
	text := resultText(t, res)
	for _, want := range []string{"gh-1", "gh-2", "gh-3", "doc-1"} {
		if !strings.Contains(text, want) {
			t.Errorf("list_documents output missing %q:\n%s", want, text)
		}
	}
}

func TestExtraToolGetDocument(t *testing.T) {
	srv := newExtraServer(t)
	defer srv.Close()

	found := srv.toolGetDocument(json.RawMessage(`{"id":"gh-1"}`))
	if found["isError"] == true {
		t.Fatalf("expected gh-1 to be found, got %#v", found)
	}
	if text := resultText(t, found); !strings.Contains(text, "gh-1") || !strings.Contains(text, "github") {
		t.Fatalf("get_document output unexpected:\n%s", text)
	}

	missing := srv.toolGetDocument(json.RawMessage(`{"id":"absent"}`))
	if missing["isError"] != true {
		t.Fatalf("expected an error for a missing document, got %#v", missing)
	}

	empty := srv.toolGetDocument(json.RawMessage(`{}`))
	if empty["isError"] != true {
		t.Fatalf("expected an error for an empty id, got %#v", empty)
	}
}

func TestExtraToolTicketIndex(t *testing.T) {
	srv := newExtraServer(t)
	defer srv.Close()

	res := srv.toolTicketIndex()
	if res["isError"] == true {
		t.Fatalf("unexpected error: %#v", res)
	}
	text := resultText(t, res)
	for _, want := range []string{`"epic"`, `"subtask"`, `"task"`} {
		if !strings.Contains(text, want) {
			t.Errorf("ticket_index output missing group %s:\n%s", want, text)
		}
	}
	// A ticket whose kind is not a known hierarchy value falls back to "task".
	if !strings.Contains(text, "gh-3") {
		t.Errorf("expected gh-3 to be listed as a task:\n%s", text)
	}
}

func TestExtraToolSearchEmptyQuery(t *testing.T) {
	srv := newExtraServer(t)
	defer srv.Close()

	res := srv.toolSearch(json.RawMessage(`{}`))
	if res["isError"] != true {
		t.Fatalf("expected an error for an empty query, got %#v", res)
	}
	if text := resultText(t, res); !strings.Contains(text, "query is required") {
		t.Fatalf("unexpected error text: %q", text)
	}
}

func TestExtraToolSearchEmbeddingFailure(t *testing.T) {
	srv := newExtraServer(t)
	defer srv.Close()

	// The Ollama endpoint is unreachable, so embedding the query fails and the
	// tool reports an error instead of panicking or returning a false success.
	res := srv.toolSearch(json.RawMessage(`{"query":"how does auth work"}`))
	if res["isError"] != true {
		t.Fatalf("expected an embedding failure tool error, got %#v", res)
	}
	if text := resultText(t, res); !strings.Contains(text, "embedding query failed") {
		t.Fatalf("unexpected error text: %q", text)
	}
}

func TestExtraFormatHits(t *testing.T) {
	if got := formatHits(nil); got != "No results." {
		t.Fatalf("formatHits(nil) = %q, want %q", got, "No results.")
	}

	hits := []store.Hit{
		{
			DocumentID: "d1", ChunkID: "d1#0", Content: "hello world", Score: 0.5,
			Source: "a.md", Type: "text", Metadata: map[string]string{"z": "2", "a": "1"},
		},
		{DocumentID: "d2", ChunkID: "d2#0", Content: "second hit", Score: 0.25},
	}
	got := formatHits(hits)
	for _, want := range []string{"hit 1", "d1", "hello world", "source: a.md", "type: text", "a=1 z=2", "hit 2", "d2", "second hit"} {
		if !strings.Contains(got, want) {
			t.Errorf("formatHits output missing %q:\n%s", want, got)
		}
	}
}

func TestExtraFormatMeta(t *testing.T) {
	if got := formatMeta(nil); got != "" {
		t.Fatalf("formatMeta(nil) = %q, want empty", got)
	}
	if got := formatMeta(map[string]string{"b": "2", "a": "1"}); got != "a=1 b=2" {
		t.Fatalf("formatMeta = %q, want sorted %q", got, "a=1 b=2")
	}
}

func TestExtraToJSON(t *testing.T) {
	got := toJSON(map[string]string{"a": "b"})
	if !strings.Contains(got, `"a": "b"`) {
		t.Fatalf("toJSON = %q", got)
	}
	if got := toJSON(nil); got != "null" {
		t.Fatalf("toJSON(nil) = %q, want %q", got, "null")
	}
	// An unmarshalable value falls back to fmt formatting instead of failing.
	if got := toJSON(make(chan int)); got == "" {
		t.Fatal("toJSON fallback should produce some text")
	}
}

func TestExtraToolError(t *testing.T) {
	res := toolError("boom")
	if res["isError"] != true {
		t.Fatalf("toolError should set isError: %#v", res)
	}
	if got := resultText(t, res); got != "boom" {
		t.Fatalf("toolError text = %q, want %q", got, "boom")
	}
}
