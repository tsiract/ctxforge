package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenErrors(t *testing.T) {
	// A parent path that is a regular file cannot be created as a directory.
	dir := t.TempDir()
	file := filepath.Join(dir, "afile")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(filepath.Join(file, "ctxforge.db")); err == nil {
		t.Fatal("expected an error when the parent exists as a file")
	}

	// Opening a directory as a database fails when the schema is applied.
	if _, err := Open(dir); err == nil {
		t.Fatal("expected an error when the path is a directory")
	}
}

func TestEnsureColumnDirect(t *testing.T) {
	st := newExtraStore(t)

	// A column that already exists is left untouched.
	if err := ensureColumn(st.db, "documents", "metadata", "metadata TEXT NOT NULL DEFAULT '{}'"); err != nil {
		t.Fatalf("existing column: %v", err)
	}
	// A missing column is added.
	if err := ensureColumn(st.db, "documents", "added_col", "added_col TEXT NOT NULL DEFAULT ''"); err != nil {
		t.Fatalf("adding a column: %v", err)
	}
	// Adding the same column again is now a no-op.
	if err := ensureColumn(st.db, "documents", "added_col", "added_col TEXT NOT NULL DEFAULT ''"); err != nil {
		t.Fatalf("re-checking an added column: %v", err)
	}

	// A closed handle surfaces the query error.
	if err := st.db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ensureColumn(st.db, "documents", "another", "another TEXT"); err == nil {
		t.Fatal("expected an error on a closed database")
	}
}

func TestDecoderErrorBranches(t *testing.T) {
	if got := decodeRoles(""); got != nil {
		t.Fatalf("decodeRoles(\"\") = %v, want nil", got)
	}
	if got := decodeRoles("{not json"); got != nil {
		t.Fatalf("decodeRoles(garbage) = %v, want nil", got)
	}
	if got := decodeMetadata(""); got != nil {
		t.Fatalf("decodeMetadata(\"\") = %v, want nil", got)
	}
	if got := decodeMetadata("{not json"); got != nil {
		t.Fatalf("decodeMetadata(garbage) = %v, want nil", got)
	}
	if got := decodeEmbedding([]byte{1, 2, 3}); got != nil {
		t.Fatalf("decodeEmbedding(3 bytes) = %v, want nil", got)
	}
}

func TestClosedStoreErrorPaths(t *testing.T) {
	st := newExtraStore(t)
	if err := st.db.Close(); err != nil {
		t.Fatal(err)
	}

	if err := st.SaveDocument(DocumentInfo{ID: "d"}, nil); err == nil {
		t.Error("SaveDocument on a closed store should error")
	}
	if _, err := st.ListDocuments(); err == nil {
		t.Error("ListDocuments on a closed store should error")
	}
	if err := st.DeleteDocument("d"); err == nil {
		t.Error("DeleteDocument on a closed store should error")
	}
	if _, err := st.Search([]float32{1}, nil, 5); err == nil {
		t.Error("Search on a closed store should error")
	}
	if _, err := st.GetKV("k", "fallback"); err == nil {
		t.Error("GetKV on a closed store should error")
	}
	if _, err := st.GetIntegration("id"); err == nil {
		t.Error("GetIntegration on a closed store should error")
	}
	if _, err := st.ListEvents(); err == nil {
		t.Error("ListEvents on a closed store should error")
	}
	if _, err := st.QueuedEvents("2026-01-01T00:00:00Z"); err == nil {
		t.Error("QueuedEvents on a closed store should error")
	}
}

func TestSearchLimitTruncation(t *testing.T) {
	st := newExtraStore(t)
	chunks := []Chunk{
		{ID: "d#0", DocumentID: "d", Content: "a", Embedding: []float32{1, 0}, Ord: 0},
		{ID: "d#1", DocumentID: "d", Content: "b", Embedding: []float32{1, 0}, Ord: 1},
		{ID: "d#2", DocumentID: "d", Content: "c", Embedding: []float32{1, 0}, Ord: 2},
	}
	if err := st.SaveDocument(DocumentInfo{ID: "d", Type: "text"}, chunks); err != nil {
		t.Fatal(err)
	}
	hits, err := st.Search([]float32{1, 0}, nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 2 {
		t.Fatalf("limit should truncate hits, got %d", len(hits))
	}
}

func TestSearchZeroQueryVector(t *testing.T) {
	st := newExtraStore(t)
	if err := st.SaveDocument(DocumentInfo{ID: "d", Type: "text"}, []Chunk{{ID: "d#0", DocumentID: "d", Content: "x", Embedding: []float32{1, 0}, Ord: 0}}); err != nil {
		t.Fatal(err)
	}
	// A non-empty but all-zero query vector has zero norm and cannot score.
	hits, err := st.Search([]float32{0, 0}, nil, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("a zero-norm query should yield no hits, got %+v", hits)
	}
}
