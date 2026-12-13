package store

import (
	"path/filepath"
	"testing"
)

func newExtraStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "extra.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestExtraSaveListDocumentFields(t *testing.T) {
	st := newExtraStore(t)
	info := DocumentInfo{
		ID: "doc-extra", Source: "readme.md", Type: "text",
		Scope:     Scope{ID: "s1", Roles: []string{"admin", "user"}},
		CreatedAt: "2026-02-01T00:00:00Z",
		Metadata:  map[string]string{"k": "v"},
	}
	chunks := []Chunk{
		{ID: "doc-extra#0", DocumentID: "doc-extra", Content: "alpha", Embedding: []float32{1, 0, 0}, Scope: Scope{ID: "s1", Roles: []string{"admin"}}, Ord: 0},
		{ID: "doc-extra#1", DocumentID: "doc-extra", Content: "beta", Embedding: []float32{0, 1, 0}, Scope: Scope{ID: "s1", Roles: []string{"admin"}}, Ord: 1},
	}
	if err := st.SaveDocument(info, chunks); err != nil {
		t.Fatalf("save: %v", err)
	}

	docs, err := st.ListDocuments()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(docs) != 1 {
		t.Fatalf("expected one document, got %+v", docs)
	}
	got := docs[0]
	if got.ID != info.ID || got.Source != info.Source || got.Type != info.Type || got.CreatedAt != info.CreatedAt {
		t.Fatalf("field mismatch: %+v", got)
	}
	if got.Chunks != len(chunks) {
		t.Fatalf("chunks = %d, want %d", got.Chunks, len(chunks))
	}
	if got.Metadata["k"] != "v" {
		t.Fatalf("metadata not round-tripped: %+v", got.Metadata)
	}
	if got.Scope.ID != "s1" || len(got.Scope.Roles) != 2 {
		t.Fatalf("scope not round-tripped: %+v", got.Scope)
	}
	if n, err := st.CountChunks(); err != nil || n != 2 {
		t.Fatalf("count chunks = %d, %v", n, err)
	}
}

func TestExtraSaveDocumentReplaces(t *testing.T) {
	st := newExtraStore(t)
	first := DocumentInfo{ID: "d", Source: "old.md", Type: "text", CreatedAt: "2026-01-01T00:00:00Z"}
	if err := st.SaveDocument(first, []Chunk{{ID: "d#0", DocumentID: "d", Content: "old", Embedding: []float32{1}, Ord: 0}}); err != nil {
		t.Fatal(err)
	}

	second := DocumentInfo{ID: "d", Source: "new.md", Type: "note", CreatedAt: "2026-01-02T00:00:00Z"}
	if err := st.SaveDocument(second, []Chunk{{ID: "d#1", DocumentID: "d", Content: "new", Embedding: []float32{1}, Ord: 0}}); err != nil {
		t.Fatal(err)
	}

	docs, err := st.ListDocuments()
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 1 {
		t.Fatalf("re-save should keep one row, got %d", len(docs))
	}
	if docs[0].Source != "new.md" || docs[0].Type != "note" {
		t.Fatalf("re-save did not replace fields: %+v", docs[0])
	}
	if n, _ := st.CountChunks(); n != 1 {
		t.Fatalf("re-save should replace chunks, got %d", n)
	}
}

func TestExtraDeleteDocumentMissing(t *testing.T) {
	st := newExtraStore(t)

	// Deleting a document that does not exist is not an error.
	if err := st.DeleteDocument("does-not-exist"); err != nil {
		t.Fatalf("deleting a missing document should not error: %v", err)
	}

	info := DocumentInfo{ID: "d", Type: "text"}
	if err := st.SaveDocument(info, []Chunk{{ID: "d#0", DocumentID: "d", Content: "x", Embedding: []float32{1}, Ord: 0}}); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteDocument("d"); err != nil {
		t.Fatal(err)
	}
	if docs, _ := st.ListDocuments(); len(docs) != 0 {
		t.Fatalf("document not deleted: %+v", docs)
	}
	if n, _ := st.CountChunks(); n != 0 {
		t.Fatalf("chunks not deleted: %d", n)
	}
}

func TestExtraKV(t *testing.T) {
	st := newExtraStore(t)

	if v, err := st.GetKV("absent", "fallback"); err != nil || v != "fallback" {
		t.Fatalf("GetKV missing = %q, %v", v, err)
	}
	if err := st.SetKV("k", "v"); err != nil {
		t.Fatal(err)
	}
	if v, err := st.GetKV("k", ""); err != nil || v != "v" {
		t.Fatalf("GetKV = %q, %v", v, err)
	}
	// Setting an existing key overwrites it.
	if err := st.SetKV("k", "v2"); err != nil {
		t.Fatal(err)
	}
	if v, _ := st.GetKV("k", ""); v != "v2" {
		t.Fatalf("SetKV did not overwrite: %q", v)
	}
}

func TestExtraIntegrations(t *testing.T) {
	st := newExtraStore(t)

	if got, err := st.GetIntegration("missing"); err != nil || got.Token != "" {
		t.Fatalf("missing integration = %+v, %v", got, err)
	}

	it := Integration{BaseURL: "https://x.atlassian.net", Email: "a@b.c", Token: "secret", Scope: Scope{ID: "default", Roles: []string{"admin"}}}
	if err := st.SaveIntegration("jira", it); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetIntegration("jira")
	if err != nil {
		t.Fatal(err)
	}
	if got.Token != "secret" || got.BaseURL != "https://x.atlassian.net" || got.Scope.ID != "default" {
		t.Fatalf("integration round-trip: %+v", got)
	}

	// An empty token on update keeps the stored one.
	if err := st.SaveIntegration("jira", Integration{BaseURL: "https://y.atlassian.net", Email: "a@b.c"}); err != nil {
		t.Fatal(err)
	}
	got, _ = st.GetIntegration("jira")
	if got.Token != "secret" || got.BaseURL != "https://y.atlassian.net" {
		t.Fatalf("empty token should be preserved: %+v", got)
	}
}

func TestExtraEventsLifecycle(t *testing.T) {
	st := newExtraStore(t)

	e := Event{
		ID: "e1", Kind: "index", Action: "run", Status: "queued", Subject: "doc",
		Detail: "d", CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-01T00:00:00Z",
	}
	if err := st.RecordEvent(e); err != nil {
		t.Fatal(err)
	}

	got, err := st.GetEvent("e1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != "index" || got.Status != "queued" || got.Subject != "doc" {
		t.Fatalf("get event mismatch: %+v", got)
	}

	if list, err := st.ListEvents(); err != nil || len(list) != 1 {
		t.Fatalf("list events = %+v, %v", list, err)
	}

	// A queued event with an empty due time is due immediately.
	if queued, err := st.QueuedEvents("2026-01-01T00:00:00Z"); err != nil || len(queued) != 1 {
		t.Fatalf("queued events = %+v, %v", queued, err)
	}

	if err := st.UpdateEvent("e1", "done", "ok", "2026-01-01T01:00:00Z"); err != nil {
		t.Fatal(err)
	}
	got, _ = st.GetEvent("e1")
	if got.Status != "done" || got.Result != "ok" || got.UpdatedAt != "2026-01-01T01:00:00Z" {
		t.Fatalf("update event failed: %+v", got)
	}

	if err := st.DeleteEvent("e1"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetEvent("e1"); err == nil {
		t.Fatal("expected an error fetching a deleted event")
	}

	// ClearEvents empties the whole audit log.
	if err := st.RecordEvent(Event{ID: "e2", Kind: "x", Action: "y", Status: "done", CreatedAt: "2026-01-02T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if err := st.ClearEvents(); err != nil {
		t.Fatal(err)
	}
	if list, _ := st.ListEvents(); len(list) != 0 {
		t.Fatalf("events not cleared: %+v", list)
	}
}

func TestExtraQueuedEventsFutureNotDue(t *testing.T) {
	st := newExtraStore(t)
	if err := st.RecordEvent(Event{ID: "future", Kind: "k", Action: "a", Status: "queued", CreatedAt: "2026-01-01T00:00:00Z", DueAt: "2030-01-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	due, err := st.QueuedEvents("2026-06-01T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 0 {
		t.Fatalf("a future event should not be due yet: %+v", due)
	}
}

func TestExtraSearchEmptyVector(t *testing.T) {
	st := newExtraStore(t)
	if err := st.SaveDocument(DocumentInfo{ID: "d", Type: "text"}, []Chunk{{ID: "d#0", DocumentID: "d", Content: "x", Embedding: []float32{1, 0}, Ord: 0}}); err != nil {
		t.Fatal(err)
	}
	hits, err := st.Search(nil, nil, 5)
	if err != nil {
		t.Fatalf("search with an empty query vector: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("an empty query vector should yield no hits, got %+v", hits)
	}
}
