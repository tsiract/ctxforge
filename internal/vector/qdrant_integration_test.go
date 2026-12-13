package vector

import (
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"testing"
	"time"
)

// newIntegrationQdrant connects to a real local Qdrant and skips when none is
// configured, so `go test ./...` stays green on a machine without Docker while
// CI (or `make qdrant-up` plus CTXFORGE_QDRANT_ADDR) exercises the real adapter.
//
//	CTXFORGE_QDRANT_ADDR=127.0.0.1:6334 go test ./internal/vector/ -run Qdrant -v
func newIntegrationQdrant(t *testing.T) *Qdrant {
	t.Helper()
	addr := os.Getenv("CTXFORGE_QDRANT_ADDR")
	if addr == "" {
		t.Skip("set CTXFORGE_QDRANT_ADDR=host:port to run the Qdrant integration test")
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("bad CTXFORGE_QDRANT_ADDR %q: %v", addr, err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("bad port in %q: %v", addr, err)
	}
	q, err := NewQdrant(QdrantConfig{Host: host, Port: port, APIKey: os.Getenv("CTXFORGE_QDRANT_API_KEY")})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = q.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := q.Health(ctx); err != nil {
		t.Skipf("Qdrant at %s is not reachable: %v", addr, err)
	}
	return q
}

// integrationCollection returns a unique collection so a test run never clobbers
// another run's vectors, and drops it again on cleanup.
func integrationCollection(t *testing.T, q *Qdrant, dim int) Collection {
	t.Helper()
	name := fmt.Sprintf("ctxforge_it_%d", time.Now().UnixNano())
	c := Collection{Name: name, Dim: dim, Distance: Cosine, Model: "it", Version: 1}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = q.client.DeleteCollection(ctx, name)
	})
	return c
}

func TestQdrantEnsureUpsertSearchDelete(t *testing.T) {
	q := newIntegrationQdrant(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	coll := integrationCollection(t, q, 2)

	if err := q.Ensure(ctx, coll); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	// Ensure is idempotent on an existing collection.
	if err := q.Ensure(ctx, coll); err != nil {
		t.Fatalf("re-ensure: %v", err)
	}
	// A dimension change against the same collection name must be rejected.
	if err := q.Ensure(ctx, Collection{Name: coll.Name, Dim: 3, Distance: Cosine}); err == nil {
		t.Fatal("a dimension mismatch must be rejected")
	}

	points := []Point{
		{ID: PointID("a#0"), Vector: []float32{1, 0}, Payload: Payload{ChunkID: "a#0", DocumentID: "a", ScopeID: "repo"}},
		{ID: PointID("a#1"), Vector: []float32{0, 1}, Payload: Payload{ChunkID: "a#1", DocumentID: "a", ScopeID: "repo", ScopeRoles: []string{"admin"}}},
		{ID: PointID("b#0"), Vector: []float32{0.9, 0.1}, Payload: Payload{ChunkID: "b#0", DocumentID: "b", ScopeID: "repo"}},
	}
	if err := q.Upsert(ctx, points); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	// A repeated upsert updates in place, it does not duplicate.
	if err := q.Upsert(ctx, points); err != nil {
		t.Fatalf("re-upsert: %v", err)
	}
	if n, err := q.Count(ctx); err != nil || n != 3 {
		t.Fatalf("count = %d (%v), want 3", n, err)
	}

	// Dense search ranks the exact match first.
	hits, err := q.Search(ctx, Query{Vector: []float32{1, 0}, Limit: 3, Filter: Filter{Roles: nil}})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) == 0 || hits[0].ChunkID != "a#0" {
		t.Fatalf("unexpected ranking: %+v", hits)
	}
	// Anonymous callers must not see the role-scoped point.
	for _, h := range hits {
		if h.ChunkID == "a#1" {
			t.Fatal("role-scoped point leaked to an anonymous query")
		}
	}
	// An admin sees it; a source-scope filter narrows the set.
	admin, err := q.Search(ctx, Query{Vector: []float32{0, 1}, Limit: 3, Filter: Filter{Roles: []string{"admin"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(admin) != 3 {
		t.Fatalf("admin should see all points, got %+v", admin)
	}

	// DeleteByDocument removes a whole document's points.
	if err := q.DeleteByDocument(ctx, "a"); err != nil {
		t.Fatalf("delete by document: %v", err)
	}
	if n, _ := q.Count(ctx); n != 1 {
		t.Fatalf("after DeleteByDocument count = %d, want 1", n)
	}
	// Delete by id removes the last one.
	if err := q.Delete(ctx, []string{PointID("b#0")}); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if n, _ := q.Count(ctx); n != 0 {
		t.Fatalf("after Delete count = %d, want 0", n)
	}
}
