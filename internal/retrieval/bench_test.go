package retrieval

import (
	"context"
	"fmt"
	"math/rand"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/tsiract/ctxforge/internal/store"
	"github.com/tsiract/ctxforge/internal/vector"
)

// benchCorpus builds n single-chunk documents with deterministic pseudo-random
// embeddings, so SQLite brute force and Qdrant/HNSW search the same data.
func benchCorpus(b *testing.B, n, dim int) (*store.Store, vector.Collection, []store.Chunk) {
	b.Helper()
	st, err := store.Open(filepath.Join(b.TempDir(), "bench.db"))
	if err != nil {
		b.Fatalf("open store: %v", err)
	}
	b.Cleanup(func() { _ = st.Close() })
	rng := rand.New(rand.NewSource(42)) //nolint:gosec // deterministic benchmark corpus, not security-sensitive
	chunks := make([]store.Chunk, 0, n)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("doc-%d", i)
		emb := make([]float32, dim)
		for j := range emb {
			emb[j] = rng.Float32()
		}
		c := store.Chunk{ID: id + "#0", DocumentID: id, Content: fmt.Sprintf("func symbol%d alpha beta gamma", i), Embedding: emb, Scope: store.Scope{ID: "repo"}}
		chunks = append(chunks, c)
	}
	info := store.DocumentInfo{ID: "bench", Source: "bench", Type: "text", Scope: store.Scope{ID: "repo"}, CreatedAt: "2026-01-01T00:00:00Z"}
	if err := st.SaveDocument(info, chunks); err != nil {
		b.Fatalf("save: %v", err)
	}
	return st, vector.Collection{Name: vector.CollectionName("bench", dim, 1), Dim: dim, Distance: vector.Cosine, Model: "bench", Version: 1}, chunks
}

func benchQuery(dim int) []float32 {
	rng := rand.New(rand.NewSource(7)) //nolint:gosec // deterministic benchmark query, not security-sensitive
	q := make([]float32, dim)
	for i := range q {
		q[i] = rng.Float32()
	}
	return q
}

// BenchmarkSQLiteBruteForce measures the legacy path: embed the query, then
// score every stored chunk in SQLite.
func BenchmarkSQLiteBruteForce(b *testing.B) {
	const dim = 128
	st, _, _ := benchCorpus(b, 2000, dim)
	q := benchQuery(dim)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.Search(q, nil, 8); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkHybridSearchMem measures the hybrid pipeline against an in-memory
// vector store, isolating the fusion/expansion cost from the Qdrant network
// hop. Swap in BenchmarkHybridSearchQdrant to include the gRPC round trip.
func BenchmarkHybridSearchMem(b *testing.B) {
	const dim = 128
	st, coll, chunks := benchCorpus(b, 2000, dim)
	mem := vector.NewMem()
	if err := mem.Ensure(context.Background(), coll); err != nil {
		b.Fatal(err)
	}
	points := make([]vector.Point, 0, len(chunks))
	for _, c := range chunks {
		points = append(points, vector.Point{ID: vector.PointID(c.ID), Vector: c.Embedding, Payload: vector.Payload{ChunkID: c.ID, DocumentID: c.DocumentID, ScopeID: "repo"}})
	}
	if err := mem.Upsert(context.Background(), points); err != nil {
		b.Fatal(err)
	}
	r := New(st, mem, coll, DefaultConfig())
	q := benchQuery(dim)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := r.Search(context.Background(), Request{Vector: q, Text: "symbol42", Limit: 8}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkHybridSearchQdrant measures the same pipeline against a real local
// Qdrant. It skips unless CTXFORGE_QDRANT_ADDR is set (see the integration
// test), so the suite stays green without Docker.
func BenchmarkHybridSearchQdrant(b *testing.B) {
	addr := os.Getenv("CTXFORGE_QDRANT_ADDR")
	if addr == "" {
		b.Skip("set CTXFORGE_QDRANT_ADDR=host:port to benchmark against Qdrant")
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		b.Fatalf("bad CTXFORGE_QDRANT_ADDR: %v", err)
	}
	port, _ := strconv.Atoi(portStr)
	vec, err := vector.NewQdrant(vector.QdrantConfig{Host: host, Port: port, APIKey: os.Getenv("CTXFORGE_QDRANT_API_KEY")})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = vec.Close() })

	const dim = 128
	st, coll, chunks := benchCorpus(b, 2000, dim)
	// A unique collection for this run.
	coll.Name = fmt.Sprintf("ctxforge_bench_%d_v1", time.Now().UnixNano())
	ctx := context.Background()
	if err := vec.Ensure(ctx, coll); err != nil {
		b.Fatalf("ensure: %v", err)
	}
	points := make([]vector.Point, 0, len(chunks))
	for _, c := range chunks {
		points = append(points, vector.Point{ID: vector.PointID(c.ID), Vector: c.Embedding, Payload: vector.Payload{ChunkID: c.ID, DocumentID: c.DocumentID, ScopeID: "repo"}})
	}
	if err := vec.Upsert(ctx, points); err != nil {
		b.Fatalf("upsert: %v", err)
	}
	r := New(st, vec, coll, DefaultConfig())
	q := benchQuery(dim)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := r.Search(ctx, Request{Vector: q, Text: "symbol42", Limit: 8}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkIndexingThroughput measures how fast points can be written, the
// indexing side of the pipeline.
func BenchmarkIndexingThroughput(b *testing.B) {
	const dim = 128
	_, coll, chunks := benchCorpus(b, 2000, dim)
	points := make([]vector.Point, 0, len(chunks))
	for _, c := range chunks {
		points = append(points, vector.Point{ID: vector.PointID(c.ID), Vector: c.Embedding, Payload: vector.Payload{ChunkID: c.ID, DocumentID: c.DocumentID, ScopeID: "repo"}})
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		mem := vector.NewMem()
		if err := mem.Ensure(context.Background(), coll); err != nil {
			b.Fatal(err)
		}
		if err := mem.Upsert(context.Background(), points); err != nil {
			b.Fatal(err)
		}
	}
}
