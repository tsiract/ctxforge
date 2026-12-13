package contextapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/tsiract/ctxforge/internal/store"
)

func newTestServer(t *testing.T, key string) *Server {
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
		{ID: "notes.md", Source: "notes.md", Type: "text", CreatedAt: "2026-01-03T00:00:00Z"},
	}
	for _, d := range seed {
		if err := st.SaveDocument(d, nil); err != nil {
			t.Fatalf("seed %s: %v", d.ID, err)
		}
	}
	st.Close()

	srv, err := New(Config{StorePath: path, APIKey: key})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	return srv
}

func do(t *testing.T, srv *Server, method, path, key string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

func TestHealthNeedsNoAuth(t *testing.T) {
	srv := newTestServer(t, "secret")
	defer srv.Close()
	rec := do(t, srv, http.MethodGet, "/v1/health", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["status"] != "ok" || body["authenticated"] != true {
		t.Fatalf("unexpected health body: %v", body)
	}
}

func TestAuthEnforced(t *testing.T) {
	srv := newTestServer(t, "secret")
	defer srv.Close()
	if rec := do(t, srv, http.MethodGet, "/v1/documents", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing key status = %d, want 401", rec.Code)
	}
	if rec := do(t, srv, http.MethodGet, "/v1/documents", "wrong"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong key status = %d, want 401", rec.Code)
	}
	if rec := do(t, srv, http.MethodGet, "/v1/documents", "secret"); rec.Code != http.StatusOK {
		t.Fatalf("valid key status = %d, want 200", rec.Code)
	}
}

func TestDescribeListsEndpoints(t *testing.T) {
	srv := newTestServer(t, "")
	defer srv.Close()
	rec := do(t, srv, http.MethodGet, "/v1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("describe status = %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	ct, ok := body["content_types"].(map[string]any)
	if !ok || ct["search"] == nil {
		t.Fatalf("describe missing content_types.search: %v", body)
	}
}

func TestTicketsGrouping(t *testing.T) {
	srv := newTestServer(t, "")
	defer srv.Close()
	rec := do(t, srv, http.MethodGet, "/v1/tickets", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("tickets status = %d", rec.Code)
	}
	var body struct {
		Groups  map[string][]store.DocumentInfo `json:"groups"`
		Tickets []store.DocumentInfo            `json:"tickets"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Groups["epic"]) != 1 || len(body.Groups["subtask"]) != 1 {
		t.Fatalf("unexpected grouping: %+v", body.Groups)
	}
	if len(body.Tickets) != 2 {
		t.Fatalf("expected 2 tickets, got %d", len(body.Tickets))
	}
}

func TestDocumentByID(t *testing.T) {
	srv := newTestServer(t, "")
	defer srv.Close()
	if rec := do(t, srv, http.MethodGet, "/v1/documents/gh-1", ""); rec.Code != http.StatusOK {
		t.Fatalf("document status = %d", rec.Code)
	}
	if rec := do(t, srv, http.MethodGet, "/v1/documents/missing", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("missing document status = %d, want 404", rec.Code)
	}
}
