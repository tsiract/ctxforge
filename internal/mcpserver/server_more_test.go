package mcpserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/store"
)

func TestNewStoreOpenError(t *testing.T) {
	file := filepath.Join(t.TempDir(), "afile")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Config{StorePath: filepath.Join(file, "db")}); err == nil {
		t.Fatal("expected an error when the store cannot be opened")
	}
}

func TestNewReadsOllamaURLFromStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kv.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetKV("ollamaUrl", "http://seeded:1234"); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	srv, err := New(Config{StorePath: path}) // OllamaURL deliberately empty
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	if got := srv.pipeline.Ollama.BaseURL; got != "http://seeded:1234" {
		t.Fatalf("ollama URL = %q, want the value read from the store", got)
	}
}

func TestServeBlankParseErrorAndPing(t *testing.T) {
	srv := newExtraServer(t)
	defer srv.Close()

	in := strings.Join([]string{
		"",                 // blank line is ignored
		"this is not json", // parse error, answered without an id
		`{"jsonrpc":"2.0","id":1,"method":"ping"}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := srv.Serve(strings.NewReader(in), &out); err != nil {
		t.Fatalf("serve: %v", err)
	}
	if !strings.Contains(out.String(), "parse error") {
		t.Fatalf("expected a parse error reply, got:\n%s", out.String())
	}
	if !strings.Contains(out.String(), `"result":{}`) {
		t.Fatalf("expected a ping result, got:\n%s", out.String())
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestServeEncodeError(t *testing.T) {
	srv := newExtraServer(t)
	defer srv.Close()

	err := srv.Serve(strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n"), failingWriter{})
	if err == nil {
		t.Fatal("expected an error when the output writer fails")
	}
}

func TestCallToolDispatchAndErrors(t *testing.T) {
	srv := newExtraServer(t)
	defer srv.Close()

	// Malformed params cannot be decoded into a tool call.
	if res := srv.callTool(json.RawMessage("{not json")); res["isError"] != true {
		t.Fatalf("expected an invalid-call error, got %#v", res)
	}
	// An unknown tool name is reported, not executed.
	if res := srv.callTool(json.RawMessage(`{"name":"nope"}`)); res["isError"] != true {
		t.Fatalf("expected an unknown-tool error, got %#v", res)
	}
	// Every known tool reachable through callTool answers without panicking.
	for _, name := range []string{"search_context", "list_documents", "get_document", "ticket_index", "context_api"} {
		params, _ := json.Marshal(map[string]any{"name": name, "arguments": map[string]any{"query": "x", "id": "gh-1"}})
		if res := srv.callTool(params); res == nil {
			t.Fatalf("tool %q returned nil", name)
		}
	}
}

func TestToolSearchSuccessAndStoreError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveDocument(
		store.DocumentInfo{ID: "d1", Source: "a.md", Type: "text", CreatedAt: "2026-01-01T00:00:00Z"},
		[]store.Chunk{{ID: "d1#0", DocumentID: "d1", Content: "hello world", Embedding: []float32{1, 0, 0}, Ord: 0}},
	); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	ollama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"embedding": []float32{1, 0, 0}})
	}))
	defer ollama.Close()

	srv, err := New(Config{StorePath: path, OllamaURL: ollama.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	res := srv.toolSearch(json.RawMessage(`{"query":"hi","limit":5}`))
	if res["isError"] == true {
		t.Fatalf("unexpected search error: %#v", res)
	}
	if text := resultText(t, res); !strings.Contains(text, "d1") {
		t.Fatalf("search output missing the hit:\n%s", text)
	}

	// With the store closed, a successful embedding is followed by a store error.
	if err := srv.store.Close(); err != nil {
		t.Fatal(err)
	}
	if res := srv.toolSearch(json.RawMessage(`{"query":"hi"}`)); res["isError"] != true {
		t.Fatalf("expected a store error after closing, got %#v", res)
	}
}

func TestToolsErrorOnClosedStore(t *testing.T) {
	srv := newExtraServer(t)
	defer srv.Close()
	if err := srv.store.Close(); err != nil {
		t.Fatal(err)
	}

	if res := srv.toolListDocuments(); res["isError"] != true {
		t.Fatalf("list_documents should error on a closed store: %#v", res)
	}
	if res := srv.toolGetDocument(json.RawMessage(`{"id":"gh-1"}`)); res["isError"] != true {
		t.Fatalf("get_document should error on a closed store: %#v", res)
	}
	if res := srv.toolTicketIndex(); res["isError"] != true {
		t.Fatalf("ticket_index should error on a closed store: %#v", res)
	}
}
