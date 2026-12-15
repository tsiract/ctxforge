package vector

import (
	"context"
	"errors"
	"testing"
)

func TestPointIDIsDeterministicAndDistinct(t *testing.T) {
	a := PointID("doc-1#0")
	if a != PointID("doc-1#0") {
		t.Fatalf("PointID is not deterministic: %q vs %q", a, PointID("doc-1#0"))
	}
	if a == PointID("doc-1#1") {
		t.Fatalf("distinct chunk ids collided on %q", a)
	}
	// A UUID is 36 characters: 8-4-4-4-12 hex digits.
	if len(a) != 36 || a[14] != '8' {
		t.Fatalf("PointID is not a v8-shaped UUID: %q", a)
	}
}

func TestCollectionNameEncodesIdentity(t *testing.T) {
	base := CollectionName("nomic-embed-text", 768, 1)
	if base != "ctxforge_nomic_embed_text_768_v1" {
		t.Fatalf("unexpected collection name: %q", base)
	}
	// A different model, dimension or version must not share a collection.
	if CollectionName("mxbai-embed", 768, 1) == base {
		t.Fatal("a different model must yield a different collection")
	}
	if CollectionName("nomic-embed-text", 1024, 1) == base {
		t.Fatal("a different dimension must yield a different collection")
	}
	if CollectionName("nomic-embed-text", 768, 2) == base {
		t.Fatal("a different schema version must yield a different collection")
	}
}

func testCollection(dim int) Collection {
	return Collection{Name: CollectionName("test", dim, 1), Dim: dim, Distance: Cosine, Model: "test", Version: 1}
}

func TestMemUpsertInPlaceAndCount(t *testing.T) {
	ctx := context.Background()
	m := NewMem()
	coll := testCollection(2)
	if err := m.Ensure(ctx, coll); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	p := Point{ID: PointID("a#0"), Vector: []float32{1, 0}, Payload: Payload{ChunkID: "a#0", DocumentID: "a"}}
	if err := m.Upsert(ctx, []Point{p}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	// Re-upserting the same chunk id must replace, not duplicate.
	p.Vector = []float32{0, 1}
	if err := m.Upsert(ctx, []Point{p}); err != nil {
		t.Fatalf("re-upsert: %v", err)
	}
	if n, _ := m.Count(ctx); n != 1 {
		t.Fatalf("repeat upsert created a duplicate: count=%d", n)
	}
	got, err := m.Search(ctx, Query{Vector: []float32{0, 1}, Limit: 1})
	if err != nil || len(got) != 1 {
		t.Fatalf("search: %v %+v", err, got)
	}
	if got[0].ChunkID != "a#0" {
		t.Fatalf("unexpected hit: %+v", got[0])
	}
}

func TestMemRejectsDimensionChange(t *testing.T) {
	ctx := context.Background()
	m := NewMem()
	if err := m.Ensure(ctx, testCollection(2)); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if err := m.Ensure(ctx, testCollection(3)); !errors.Is(err, ErrNotReady) {
		t.Fatalf("a dimension change must be rejected, got %v", err)
	}
}

func TestMemSearchRanksByCosine(t *testing.T) {
	ctx := context.Background()
	m := NewMem()
	if err := m.Ensure(ctx, testCollection(2)); err != nil {
		t.Fatal(err)
	}
	_ = m.Upsert(ctx, []Point{
		{ID: PointID("near#0"), Vector: []float32{1, 0}, Payload: Payload{ChunkID: "near#0"}},
		{ID: PointID("far#0"), Vector: []float32{0, 1}, Payload: Payload{ChunkID: "far#0"}},
	})
	got, err := m.Search(ctx, Query{Vector: []float32{1, 0.1}, Limit: 5})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(got) != 2 || got[0].ChunkID != "near#0" {
		t.Fatalf("worst ranking: %+v", got)
	}
}

func TestMemFilterByScopeRolesAndFields(t *testing.T) {
	ctx := context.Background()
	m := NewMem()
	if err := m.Ensure(ctx, testCollection(2)); err != nil {
		t.Fatal(err)
	}
	_ = m.Upsert(ctx, []Point{
		{ID: PointID("pub#0"), Vector: []float32{1, 0}, Payload: Payload{ChunkID: "pub#0", ScopeID: "s", Source: "a.go", Type: "text"}},
		{ID: PointID("sec#0"), Vector: []float32{1, 0}, Payload: Payload{ChunkID: "sec#0", ScopeID: "s", ScopeRoles: []string{"admin"}, Source: "b.go", Type: "text"}},
	})
	// An anonymous caller sees only the public point.
	pub, _ := m.Search(ctx, Query{Vector: []float32{1, 0}, Limit: 5, Filter: Filter{Roles: nil}})
	for _, h := range pub {
		if h.ChunkID == "sec#0" {
			t.Fatal("a role-scoped point leaked to an anonymous query")
		}
	}
	// The admin sees both; a source filter narrows to one.
	admin, _ := m.Search(ctx, Query{Vector: []float32{1, 0}, Limit: 5, Filter: Filter{Roles: []string{"admin"}}})
	if len(admin) != 2 {
		t.Fatalf("admin should see both points, got %+v", admin)
	}
	src, _ := m.Search(ctx, Query{Vector: []float32{1, 0}, Limit: 5, Filter: Filter{Roles: []string{"admin"}, Source: "b.go"}})
	if len(src) != 1 || src[0].ChunkID != "sec#0" {
		t.Fatalf("source filter failed: %+v", src)
	}
	// A scope filter that matches nothing returns nothing.
	none, _ := m.Search(ctx, Query{Vector: []float32{1, 0}, Limit: 5, Filter: Filter{ScopeID: "other"}})
	if len(none) != 0 {
		t.Fatalf("scope filter leaked: %+v", none)
	}
}

func TestMemDeleteByDocumentAndExclude(t *testing.T) {
	ctx := context.Background()
	m := NewMem()
	if err := m.Ensure(ctx, testCollection(2)); err != nil {
		t.Fatal(err)
	}
	_ = m.Upsert(ctx, []Point{
		{ID: PointID("a#0"), Vector: []float32{1, 0}, Payload: Payload{ChunkID: "a#0", DocumentID: "a"}},
		{ID: PointID("a#1"), Vector: []float32{1, 0}, Payload: Payload{ChunkID: "a#1", DocumentID: "a"}},
		{ID: PointID("b#0"), Vector: []float32{1, 0}, Payload: Payload{ChunkID: "b#0", DocumentID: "b"}},
	})
	if err := m.DeleteByDocument(ctx, "a"); err != nil {
		t.Fatalf("delete by document: %v", err)
	}
	if n, _ := m.Count(ctx); n != 1 {
		t.Fatalf("delete by document left %d points", n)
	}
	// Exclude removes an id from a result set.
	got, _ := m.Search(ctx, Query{Vector: []float32{1, 0}, Limit: 5, Filter: Filter{Exclude: []string{PointID("b#0")}}})
	if len(got) != 0 {
		t.Fatalf("exclude failed: %+v", got)
	}
	if err := m.Delete(ctx, []string{PointID("b#0")}); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if n, _ := m.Count(ctx); n != 0 {
		t.Fatalf("delete left %d points", n)
	}
}

func TestMemHealthErrorPropagates(t *testing.T) {
	m := NewMem()
	if err := m.Health(context.Background()); err != nil {
		t.Fatalf("healthy store reported %v", err)
	}
	sentinel := errors.New("qdrant down")
	m.SetHealthError(sentinel)
	if err := m.Health(context.Background()); !errors.Is(err, sentinel) {
		t.Fatalf("health error not propagated: %v", err)
	}
}
