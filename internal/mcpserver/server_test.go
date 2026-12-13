package mcpserver

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/store"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ctxforge.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	seed := []store.DocumentInfo{
		{
			ID: "gh-1", Source: "https://github.com/o/r/issues/1", Type: "github", CreatedAt: "2026-01-01T00:00:00Z",
			Metadata: map[string]string{"provider": "github", "kind": "epic", "key": "o/r#1"},
		},
		{
			ID: "gh-2", Source: "https://github.com/o/r/issues/2", Type: "github", CreatedAt: "2026-01-02T00:00:00Z",
			Metadata: map[string]string{"provider": "github", "kind": "subtask", "parent": "o/r#1"},
		},
	}
	for _, d := range seed {
		if err := st.SaveDocument(d, nil); err != nil {
			t.Fatalf("seed %s: %v", d.ID, err)
		}
	}
	st.Close()

	srv, err := New(Config{StorePath: path, APIBase: "http://127.0.0.1:7718"})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	return srv
}

// exchange runs the given request lines through Serve and returns decoded replies.
func exchange(t *testing.T, srv *Server, lines ...string) []map[string]any {
	t.Helper()
	in := strings.NewReader(strings.Join(lines, "\n") + "\n")
	var out bytes.Buffer
	if err := srv.Serve(in, &out); err != nil {
		t.Fatalf("serve: %v", err)
	}
	var replies []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("decode reply %q: %v", line, err)
		}
		replies = append(replies, m)
	}
	return replies
}

func TestInitialize(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	replies := exchange(t, srv, `{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	if len(replies) != 1 {
		t.Fatalf("expected 1 reply, got %d", len(replies))
	}
	result := replies[0]["result"].(map[string]any)
	info := result["serverInfo"].(map[string]any)
	if info["name"] != serverName {
		t.Fatalf("server name = %v, want %s", info["name"], serverName)
	}
	if instr, _ := result["instructions"].(string); !strings.Contains(instr, "HTTP Context API") {
		t.Fatalf("instructions should point at the HTTP API, got %q", instr)
	}
}

func TestNotificationProducesNoReply(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	replies := exchange(t, srv, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	if len(replies) != 0 {
		t.Fatalf("notifications must not be answered, got %d replies", len(replies))
	}
}

func TestToolsList(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	replies := exchange(t, srv, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	tools := replies[0]["result"].(map[string]any)["tools"].([]any)
	names := map[string]bool{}
	for _, tool := range tools {
		names[tool.(map[string]any)["name"].(string)] = true
	}
	for _, want := range []string{"search_context", "list_documents", "get_document", "ticket_index", "context_api"} {
		if !names[want] {
			t.Errorf("tool %q missing from tools/list", want)
		}
	}
}

func TestContextApiToolDescribesEndpoints(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	replies := exchange(t, srv, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"context_api","arguments":{}}}`)
	result := replies[0]["result"].(map[string]any)
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(text, "/v1/search") || !strings.Contains(text, "Authorization: Bearer") {
		t.Fatalf("context_api text missing API details:\n%s", text)
	}
}

func TestTicketIndexTool(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	replies := exchange(t, srv, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"ticket_index","arguments":{}}}`)
	result := replies[0]["result"].(map[string]any)
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(text, `"epic"`) || !strings.Contains(text, `"subtask"`) {
		t.Fatalf("ticket_index output missing groups:\n%s", text)
	}
}

func TestUnknownMethod(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	replies := exchange(t, srv, `{"jsonrpc":"2.0","id":5,"method":"does/not/exist"}`)
	if replies[0]["error"] == nil {
		t.Fatalf("expected an error for unknown method, got %v", replies[0])
	}
}

func TestGetDocumentTool(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	replies := exchange(t, srv, `{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"get_document","arguments":{"id":"gh-1"}}}`)
	result := replies[0]["result"].(map[string]any)
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(text, "gh-1") || !strings.Contains(text, "github") {
		t.Fatalf("get_document output unexpected:\n%s", text)
	}
}
