package rag

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/tsiract/ctxforge/internal/store"
	"github.com/tsiract/ctxforge/internal/vector"
)

func openSyncStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "ctxforge.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func syncCollection() vector.Collection {
	return vector.Collection{Name: vector.CollectionName("test", 2, 1), Dim: 2, Distance: vector.Cosine, Model: "test", Version: 1}
}

func addSyncDoc(t *testing.T, st *store.Store, id string, chunks ...store.Chunk) {
	t.Helper()
	for i := range chunks {
		chunks[i].DocumentID = id
		chunks[i].Ord = i
		if chunks[i].Scope.ID == "" {
			chunks[i].Scope = store.Scope{ID: "repo"}
		}
	}
	info := store.DocumentInfo{ID: id, Source: id, Type: "text", Scope: store.Scope{ID: "repo"}, CreatedAt: "2026-01-01T00:00:00Z"}
	if err := st.SaveDocument(info, chunks); err != nil {
		t.Fatalf("save %s: %v", id, err)
	}
}

func TestMigrateCopiesExistingEmbeddings(t *testing.T) {
	ctx := context.Background()
	st := openSyncStore(t)
	addSyncDoc(t, st, "a", store.Chunk{ID: "a#0", Content: "one", Embedding: []float32{1, 0}}, store.Chunk{ID: "a#1", Content: "two", Embedding: []float32{0, 1}})
	addSyncDoc(t, st, "b", store.Chunk{ID: "b#0", Content: "three", Embedding: []float32{1, 1}})
	mem := vector.NewMem()
	sy := NewSync(st, mem, syncCollection())

	rep, err := sy.Migrate(ctx, SyncOptions{})
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if rep.DocumentsSynced != 2 || rep.PointsUpserted != 3 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if len(rep.Failures) != 0 {
		t.Fatalf("unexpected failures: %v", rep.Failures)
	}
	if rep.VectorCount != 3 {
		t.Fatalf("vector count = %d, want 3", rep.VectorCount)
	}
	// Every document is now marked synced, so a second pass has nothing to do.
	rep2, err := sy.Migrate(ctx, SyncOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Scanned != 0 || rep2.PointsUpserted != 0 {
		t.Fatalf("migration is not idempotent: %+v", rep2)
	}
	res, err := sy.Verify(ctx, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Match || res.SQLiteChunks != 3 || res.VectorCount != 3 {
		t.Fatalf("verify failed: %+v", res)
	}
}

func TestMigrateIsResumable(t *testing.T) {
	ctx := context.Background()
	st := openSyncStore(t)
	addSyncDoc(t, st, "a", store.Chunk{ID: "a#0", Content: "one", Embedding: []float32{1, 0}})
	addSyncDoc(t, st, "b", store.Chunk{ID: "b#0", Content: "two", Embedding: []float32{0, 1}})
	mem := vector.NewMem()
	sy := NewSync(st, mem, syncCollection())

	first, err := sy.Migrate(ctx, SyncOptions{MaxDocuments: 1})
	if err != nil {
		t.Fatal(err)
	}
	if first.Scanned != 1 || first.DocumentsSynced != 1 {
		t.Fatalf("bounded pass handled %+v", first)
	}
	// The second pass resumes with the remaining document.
	second, err := sy.Migrate(ctx, SyncOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if second.Scanned != 1 || second.DocumentsSynced != 1 {
		t.Fatalf("resume handled %+v", second)
	}
	if n, _ := mem.Count(ctx); n != 2 {
		t.Fatalf("vector count = %d, want 2", n)
	}
}

func TestSyncSkipsWrongDimensionChunk(t *testing.T) {
	ctx := context.Background()
	st := openSyncStore(t)
	// One chunk has a 3-element embedding while the collection is 2-dim.
	addSyncDoc(t, st, "a",
		store.Chunk{ID: "a#0", Content: "good", Embedding: []float32{1, 0}},
		store.Chunk{ID: "a#1", Content: "bad", Embedding: []float32{1, 2, 3}},
	)
	mem := vector.NewMem()
	sy := NewSync(st, mem, syncCollection())
	rep, err := sy.Migrate(ctx, SyncOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.SkippedChunks != 1 {
		t.Fatalf("a wrong-dimension chunk must be counted, got %+v", rep)
	}
	if rep.PointsUpserted != 1 {
		t.Fatalf("only the good chunk should be upserted, got %d", rep.PointsUpserted)
	}
}

type flakyStore struct {
	*vector.Mem
	fail bool
}

func (f *flakyStore) Upsert(ctx context.Context, points []vector.Point) error {
	if f.fail {
		return errors.New("simulated upsert failure")
	}
	return f.Mem.Upsert(ctx, points)
}

func TestMigrateReportsFailureAndRecovers(t *testing.T) {
	ctx := context.Background()
	st := openSyncStore(t)
	addSyncDoc(t, st, "a", store.Chunk{ID: "a#0", Content: "one", Embedding: []float32{1, 0}})
	flaky := &flakyStore{Mem: vector.NewMem(), fail: true}
	sy := NewSync(st, flaky, syncCollection())

	rep, err := sy.Migrate(ctx, SyncOptions{})
	if err != nil {
		t.Fatalf("migrate returned a hard error instead of reporting: %v", err)
	}
	if len(rep.Failures) == 0 {
		t.Fatal("a failed upsert must be reported, not silently skipped")
	}
	if rep.DocumentsSynced != 0 {
		t.Fatalf("a failed document must not be marked synced: %+v", rep)
	}
	// The document is now in the "error" state; once the store recovers the
	// next pass retries it without manual intervention.
	flaky.fail = false
	rep2, err := sy.Migrate(ctx, SyncOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep2.DocumentsSynced != 1 {
		t.Fatalf("recovery pass did not sync the errored document: %+v", rep2)
	}
}

func TestSyncClearsStalePointsWhenDocumentShrinks(t *testing.T) {
	ctx := context.Background()
	st := openSyncStore(t)
	addSyncDoc(t, st, "a", store.Chunk{ID: "a#0", Content: "one", Embedding: []float32{1, 0}}, store.Chunk{ID: "a#1", Content: "two", Embedding: []float32{0, 1}})
	mem := vector.NewMem()
	sy := NewSync(st, mem, syncCollection())
	if _, err := sy.Migrate(ctx, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	if n, _ := mem.Count(ctx); n != 2 {
		t.Fatalf("setup vector count = %d", n)
	}
	// Re-save the document with a single chunk: the stale point must go.
	addSyncDoc(t, st, "a", store.Chunk{ID: "a#0", Content: "one", Embedding: []float32{1, 0}})
	if _, err := sy.Migrate(ctx, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	if n, _ := mem.Count(ctx); n != 1 {
		t.Fatalf("stale vector point was not removed: count = %d", n)
	}
}

func TestVerifyDetectsCountMismatch(t *testing.T) {
	ctx := context.Background()
	st := openSyncStore(t)
	addSyncDoc(t, st, "a", store.Chunk{ID: "a#0", Content: "one", Embedding: []float32{1, 0}}, store.Chunk{ID: "a#1", Content: "two", Embedding: []float32{0, 1}})
	mem := vector.NewMem()
	coll := syncCollection()
	if err := mem.Ensure(ctx, coll); err != nil {
		t.Fatal(err)
	}
	// Only one of the two chunks is in the index.
	if err := mem.Upsert(ctx, []vector.Point{{ID: vector.PointID("a#0"), Vector: []float32{1, 0}, Payload: vector.Payload{ChunkID: "a#0"}}}); err != nil {
		t.Fatal(err)
	}
	sy := NewSync(st, mem, coll)
	res, err := sy.Verify(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if res.Match {
		t.Fatalf("verify must detect a count mismatch: %+v", res)
	}
}

func TestSyncDeleteDocumentRemovesPoints(t *testing.T) {
	ctx := context.Background()
	st := openSyncStore(t)
	addSyncDoc(t, st, "a", store.Chunk{ID: "a#0", Content: "one", Embedding: []float32{1, 0}})
	mem := vector.NewMem()
	sy := NewSync(st, mem, syncCollection())
	if _, err := sy.Migrate(ctx, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := sy.DeleteDocument(ctx, "a"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if n, _ := mem.Count(ctx); n != 0 {
		t.Fatalf("vectors not deleted: %d", n)
	}
	if n, _ := st.CountChunks(); n != 0 {
		t.Fatalf("chunks not deleted: %d", n)
	}
}
