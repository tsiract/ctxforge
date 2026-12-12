package store

import (
	"path/filepath"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "ctxforge.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestSaveAndListRoundTrip(t *testing.T) {
	st := openTestStore(t)
	info := DocumentInfo{ID: "doc-1", Source: "a.md", Type: "text", Scope: Scope{ID: "default"}, CreatedAt: "2026-01-01T00:00:00Z"}
	chunks := []Chunk{
		{ID: "doc-1#0", DocumentID: "doc-1", Content: "first", Embedding: []float32{1, 0}, Scope: Scope{ID: "default"}, Ord: 0},
		{ID: "doc-1#1", DocumentID: "doc-1", Content: "second", Embedding: []float32{0, 1}, Scope: Scope{ID: "default"}, Ord: 1},
	}
	if err := st.SaveDocument(info, chunks); err != nil {
		t.Fatalf("save: %v", err)
	}
	docs, err := st.ListDocuments()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(docs) != 1 || docs[0].ID != "doc-1" || docs[0].Chunks != 2 {
		t.Fatalf("unexpected documents: %+v", docs)
	}
	n, err := st.CountChunks()
	if err != nil || n != 2 {
		t.Fatalf("count chunks = %d, %v", n, err)
	}
	// Re-saving replaces the previous chunks rather than appending.
	if err := st.SaveDocument(info, chunks[:1]); err != nil {
		t.Fatalf("resave: %v", err)
	}
	if n, _ = st.CountChunks(); n != 1 {
		t.Fatalf("after replace, chunks = %d", n)
	}
}

func TestSearchRanksAndHonorsRoles(t *testing.T) {
	st := openTestStore(t)
	public := DocumentInfo{ID: "public", Type: "text", CreatedAt: "2026-01-01T00:00:00Z"}
	private := DocumentInfo{ID: "private", Type: "text", Scope: Scope{ID: "s", Roles: []string{"admin"}}, CreatedAt: "2026-01-01T00:00:00Z"}
	if err := st.SaveDocument(public, []Chunk{{ID: "public#0", DocumentID: "public", Content: "public text", Embedding: []float32{1, 0}, Ord: 0}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveDocument(private, []Chunk{{ID: "private#0", DocumentID: "private", Content: "secret text", Embedding: []float32{1, 1}, Scope: Scope{Roles: []string{"admin"}}, Ord: 0}}); err != nil {
		t.Fatal(err)
	}

	anonymous, err := st.Search([]float32{1, 1}, nil, 5)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(anonymous) != 1 || anonymous[0].DocumentID != "public" {
		t.Fatalf("anonymous should only see public chunks, got %+v", anonymous)
	}

	admin, err := st.Search([]float32{1, 1}, []string{"admin"}, 5)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(admin) != 2 {
		t.Fatalf("admin should see both chunks, got %+v", admin)
	}
	if admin[0].DocumentID != "private" {
		t.Fatalf("closest chunk should rank first, got %+v", admin[0])
	}
}

func TestDeleteDocument(t *testing.T) {
	st := openTestStore(t)
	info := DocumentInfo{ID: "d", Type: "text"}
	if err := st.SaveDocument(info, []Chunk{{ID: "d#0", DocumentID: "d", Content: "x", Embedding: []float32{1}, Ord: 0}}); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteDocument("d"); err != nil {
		t.Fatal(err)
	}
	docs, _ := st.ListDocuments()
	if len(docs) != 0 {
		t.Fatalf("document not deleted: %+v", docs)
	}
	if n, _ := st.CountChunks(); n != 0 {
		t.Fatalf("chunks not deleted: %d", n)
	}
}

func TestKVAndIntegrations(t *testing.T) {
	st := openTestStore(t)
	if v, err := st.GetKV("missing", "fallback"); err != nil || v != "fallback" {
		t.Fatalf("GetKV fallback = %q, %v", v, err)
	}
	if err := st.SetKV("chatModel", "llama3.1"); err != nil {
		t.Fatal(err)
	}
	if v, _ := st.GetKV("chatModel", ""); v != "llama3.1" {
		t.Fatalf("GetKV = %q", v)
	}

	it := Integration{BaseURL: "https://x.atlassian.net", Email: "a@b.c", Token: "secret", Scope: Scope{ID: "default", Roles: []string{"admin"}}}
	if err := st.SaveIntegration("jira", it); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetIntegration("jira")
	if err != nil {
		t.Fatal(err)
	}
	if got.Token != "secret" || got.Scope.ID != "default" || len(got.Scope.Roles) != 1 {
		t.Fatalf("integration round-trip failed: %+v", got)
	}
	// An empty token on update keeps the stored one.
	it.Token = ""
	it.BaseURL = "https://y.atlassian.net"
	if err := st.SaveIntegration("jira", it); err != nil {
		t.Fatal(err)
	}
	got, _ = st.GetIntegration("jira")
	if got.Token != "secret" || got.BaseURL != "https://y.atlassian.net" {
		t.Fatalf("empty token should be preserved: %+v", got)
	}
}
