package retrieval

import (
	"context"
	"math"
	"path/filepath"
	"testing"

	"github.com/tsiract/ctxforge/internal/store"
	"github.com/tsiract/ctxforge/internal/vector"
)

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "ctxforge.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func saveDoc(t *testing.T, st *store.Store, id string, scope store.Scope, chunks ...store.Chunk) {
	t.Helper()
	for i := range chunks {
		chunks[i].DocumentID = id
		chunks[i].Scope = scope
		chunks[i].Ord = i
		if chunks[i].ID == "" {
			chunks[i].ID = id + "#" + string(rune('0'+i))
		}
	}
	info := store.DocumentInfo{ID: id, Source: id, Type: "text", Scope: scope, CreatedAt: "2026-01-01T00:00:00Z"}
	if err := st.SaveDocument(info, chunks); err != nil {
		t.Fatalf("save %s: %v", id, err)
	}
}

func testCollection() vector.Collection {
	return vector.Collection{Name: vector.CollectionName("test", 2, 1), Dim: 2, Distance: vector.Cosine, Model: "test", Version: 1}
}

func TestBM25RanksByRelevance(t *testing.T) {
	ix := newBM25([]LexDoc{
		{ID: "a", Content: "the quick brown fox jumps"},
		{ID: "b", Content: "quick quick quick fox"},
		{ID: "c", Content: "an unrelated sentence about nothing"},
	})
	hits := ix.search("quick fox", 10)
	if len(hits) == 0 {
		t.Fatal("no BM25 hits")
	}
	if hits[0].ID != "b" {
		t.Fatalf("expected the highest-tf document first, got %+v", hits)
	}
	// A term present in no document yields no hits.
	if got := ix.search("zzzznotpresent", 10); len(got) != 0 {
		t.Fatalf("unexpected hits for an absent term: %+v", got)
	}
}

func TestRRFFusesBothLists(t *testing.T) {
	dense := []vector.Scored{{ChunkID: "a", Score: 0.9}, {ChunkID: "b", Score: 0.8}, {ChunkID: "c", Score: 0.7}}
	lexical := []LexHit{{ID: "b", Score: 5}, {ID: "d", Score: 4}}
	fused := rrf(dense, lexical, DefaultConfig())
	if len(fused) != 4 {
		t.Fatalf("fusion lost candidates: %+v", fused)
	}
	// "b" appears in both lists, so fusion must rank it first.
	if fused[0].id != "b" {
		t.Fatalf("an item found by both lists should win, got %+v", fused[0])
	}
	if fused[0].denseRank == 0 || fused[0].lexRank == 0 {
		t.Fatalf("fusion must preserve original ranks for diagnostics: %+v", fused[0])
	}
}

func TestHybridSearchAndScopeIsolation(t *testing.T) {
	st := openStore(t)
	saveDoc(t, st, "code", store.Scope{ID: "repo"},
		store.Chunk{ID: "code#0", Content: "func DeleteDocument removes a document point_id", Embedding: []float32{1, 0}},
	)
	saveDoc(t, st, "secret", store.Scope{ID: "ops", Roles: []string{"admin"}},
		store.Chunk{ID: "secret#0", Content: "secret deploy credentials and tokens", Embedding: []float32{0.2, 0.98}},
	)

	mem := vector.NewMem()
	coll := testCollection()
	if err := mem.Ensure(context.Background(), coll); err != nil {
		t.Fatal(err)
	}
	if err := mem.Upsert(context.Background(), []vector.Point{
		{ID: vector.PointID("code#0"), Vector: []float32{1, 0}, Payload: vector.Payload{ChunkID: "code#0", DocumentID: "code", ScopeID: "repo"}},
		{ID: vector.PointID("secret#0"), Vector: []float32{0.2, 0.98}, Payload: vector.Payload{ChunkID: "secret#0", DocumentID: "secret", ScopeID: "ops", ScopeRoles: []string{"admin"}}},
	}); err != nil {
		t.Fatal(err)
	}
	r := New(st, mem, coll, DefaultConfig())

	// Anonymous: the role-scoped chunk must never come back.
	anon, err := r.Search(context.Background(), Request{Vector: []float32{1, 0}, Text: "DeleteDocument", Limit: 5})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	for _, h := range anon {
		if h.DocumentID == "secret" {
			t.Fatalf("scope leak to an anonymous caller: %+v", h)
		}
	}
	if len(anon) == 0 || anon[0].ChunkID != "code#0" {
		t.Fatalf("expected the code chunk first, got %+v", anon)
	}

	// Admin: both are visible.
	admin, err := r.Search(context.Background(), Request{Vector: []float32{1, 0}, Text: "credentials", Roles: []string{"admin"}, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(admin) < 2 {
		t.Fatalf("admin should see both documents, got %+v", admin)
	}

	// Scope filter restricts to one scope even for an admin.
	scoped, err := r.Search(context.Background(), Request{Vector: []float32{1, 0}, Text: "credentials", Roles: []string{"admin"}, ScopeID: "ops", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range scoped {
		if h.DocumentID != "secret" {
			t.Fatalf("scope filter leaked %+v", h)
		}
	}
}

func TestContextExpansionPullsNeighbors(t *testing.T) {
	st := openStore(t)
	scope := store.Scope{ID: "repo"}
	saveDoc(t, st, "d", scope,
		store.Chunk{ID: "d#0", Content: "package intro", Embedding: []float32{0.3, 0.95}},
		store.Chunk{ID: "d#1", Content: "func Target the answer symbol", Embedding: []float32{1, 0}},
		store.Chunk{ID: "d#2", Content: "closing notes", Embedding: []float32{0.4, 0.9}},
	)
	mem := vector.NewMem()
	coll := testCollection()
	_ = mem.Ensure(context.Background(), coll)
	_ = mem.Upsert(context.Background(), []vector.Point{
		{ID: vector.PointID("d#0"), Vector: []float32{0.3, 0.95}, Payload: vector.Payload{ChunkID: "d#0", DocumentID: "d", ScopeID: "repo"}},
		{ID: vector.PointID("d#1"), Vector: []float32{1, 0}, Payload: vector.Payload{ChunkID: "d#1", DocumentID: "d", ScopeID: "repo"}},
		{ID: vector.PointID("d#2"), Vector: []float32{0.4, 0.9}, Payload: vector.Payload{ChunkID: "d#2", DocumentID: "d", ScopeID: "repo"}},
	})
	r := New(st, mem, coll, DefaultConfig())
	hits, err := r.Search(context.Background(), Request{Vector: []float32{1, 0}, Text: "Target", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, h := range hits {
		seen[h.ChunkID] = true
	}
	if !seen["d#1"] {
		t.Fatalf("the seed chunk is missing: %+v", hits)
	}
	if !seen["d#0"] && !seen["d#2"] {
		t.Fatalf("context expansion did not pull any neighbor: %+v", hits)
	}
}

func TestSearcherDegradesWhenVectorStoreNotReady(t *testing.T) {
	st := openStore(t)
	saveDoc(t, st, "code", store.Scope{ID: "repo"},
		store.Chunk{ID: "code#0", Content: "func DeleteDocument removes a document", Embedding: []float32{1, 0}},
	)
	// A Mem store that was never Ensured: its Search errors, exactly like an
	// unreachable Qdrant, so the searcher must fall back and report it.
	mem := vector.NewMem()
	searcher := NewSearcher(st, mem, DefaultConfig(), func() string { return "test" })
	hits, degraded, err := searcher.Search(context.Background(), Request{Vector: []float32{1, 0}, Text: "DeleteDocument", Limit: 5})
	if err != nil {
		t.Fatalf("search should degrade, not error: %v", err)
	}
	if !degraded {
		t.Fatal("an unavailable vector store must be reported as degraded")
	}
	if len(hits) == 0 || hits[0].ChunkID != "code#0" {
		t.Fatalf("the SQLite fallback should still answer: %+v", hits)
	}
}

func TestSearcherAnswersLexicallyWithoutQueryVector(t *testing.T) {
	st := openStore(t)
	saveDoc(t, st, "code", store.Scope{ID: "repo"},
		store.Chunk{ID: "code#0", Content: "func DeleteDocument removes a document point_id", Embedding: []float32{1, 0}},
	)
	mem := vector.NewMem()
	coll := testCollection()
	if err := mem.Ensure(context.Background(), coll); err != nil {
		t.Fatal(err)
	}
	if err := mem.Upsert(context.Background(), []vector.Point{
		{ID: vector.PointID("code#0"), Vector: []float32{1, 0}, Payload: vector.Payload{ChunkID: "code#0", DocumentID: "code", ScopeID: "repo"}},
	}); err != nil {
		t.Fatal(err)
	}
	searcher := NewSearcher(st, mem, DefaultConfig(), func() string { return "test" })

	// No query vector — the embedder was unavailable — must still answer from
	// the lexical index rather than failing the query.
	hits, degraded, err := searcher.Search(context.Background(), Request{Text: "DeleteDocument", Limit: 5})
	if err != nil {
		t.Fatalf("a vectorless query should answer lexically, not error: %v", err)
	}
	if !degraded {
		t.Fatal("a lexical-only answer must be reported as degraded")
	}
	if len(hits) == 0 || hits[0].ChunkID != "code#0" {
		t.Fatalf("expected the lexical hit, got %+v", hits)
	}
}

func TestSearcherAnswersLexicallyWithoutVectorStore(t *testing.T) {
	st := openStore(t)
	saveDoc(t, st, "code", store.Scope{ID: "repo"},
		store.Chunk{ID: "code#0", Content: "func DeleteDocument removes a document", Embedding: []float32{1, 0}},
	)
	// No vector store at all: a vectorless query must still be answerable.
	searcher := NewSearcher(st, nil, DefaultConfig(), func() string { return "test" })
	hits, degraded, err := searcher.Search(context.Background(), Request{Text: "DeleteDocument", Limit: 5})
	if err != nil {
		t.Fatalf("a vectorless query should answer lexically, not error: %v", err)
	}
	if !degraded {
		t.Fatal("a lexical-only answer must be reported as degraded")
	}
	if len(hits) == 0 || hits[0].ChunkID != "code#0" {
		t.Fatalf("expected the lexical hit, got %+v", hits)
	}
}

// ---- retrieval quality metrics -------------------------------------------------

// recallAt, precisionAt, mrr and ndcg measure a ranked result against the
// labeled set of relevant chunk ids, so a change to the pipeline can be judged
// by numbers rather than a vibe.
func recallAt(ranked, relevant []string, k int) float64 {
	if len(relevant) == 0 {
		return 0
	}
	rel := index(relevant)
	hit := 0
	for i := 0; i < len(ranked) && i < k; i++ {
		if rel[ranked[i]] {
			hit++
		}
	}
	return float64(hit) / float64(len(relevant))
}

func precisionAt(ranked, relevant []string, k int) float64 {
	if k == 0 {
		return 0
	}
	rel := index(relevant)
	hit := 0
	for i := 0; i < len(ranked) && i < k; i++ {
		if rel[ranked[i]] {
			hit++
		}
	}
	return float64(hit) / float64(k)
}

func mrr(ranked, relevant []string) float64 {
	rel := index(relevant)
	for i, id := range ranked {
		if rel[id] {
			return 1 / float64(i+1)
		}
	}
	return 0
}

func ndcg(ranked, relevant []string, k int) float64 {
	rel := index(relevant)
	dcg := 0.0
	for i := 0; i < len(ranked) && i < k; i++ {
		if rel[ranked[i]] {
			dcg += 1 / math.Log2(float64(i)+2)
		}
	}
	ideal := 0.0
	for i := 0; i < len(relevant) && i < k; i++ {
		ideal += 1 / math.Log2(float64(i)+2)
	}
	if ideal == 0 {
		return 0
	}
	return dcg / ideal
}

func index(ids []string) map[string]bool {
	m := map[string]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m
}

func rankedIDs(hits []store.Hit) []string {
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.ChunkID
	}
	return out
}

func TestRetrievalQualityOnLabeledSet(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	mem := vector.NewMem()
	coll := testCollection()
	if err := mem.Ensure(ctx, coll); err != nil {
		t.Fatal(err)
	}
	// Each query equals one chunk's embedding, so the relevant chunk is the
	// known nearest neighbor. This measures the pipeline end-to-end, not a
	// hand-tuned ranking.
	embeddings := [][]float32{{1, 0}, {0, 1}, {0.707, 0.707}, {1, 0.1}, {0.1, 1}}
	points := make([]vector.Point, 0, len(embeddings))
	for i, e := range embeddings {
		id := "doc" + string(rune('a'+i))
		saveDogChunk(t, st, id, i, e)
		points = append(points, vector.Point{ID: vector.PointID(id + "#0"), Vector: e, Payload: vector.Payload{ChunkID: id + "#0", DocumentID: id, ScopeID: "repo"}})
	}
	if err := mem.Upsert(ctx, points); err != nil {
		t.Fatal(err)
	}
	r := New(st, mem, coll, DefaultConfig())
	totalRecall, totalPrecision, totalMRR, totalNDCG := 0.0, 0.0, 0.0, 0.0
	for i, e := range embeddings {
		relevant := []string{"doc" + string(rune('a'+i)) + "#0"}
		hits, err := r.Search(ctx, Request{Vector: e, Limit: 5})
		if err != nil {
			t.Fatalf("search %d: %v", i, err)
		}
		ranked := rankedIDs(hits)
		totalRecall += recallAt(ranked, relevant, 3)
		totalPrecision += precisionAt(ranked, relevant, 3)
		totalMRR += mrr(ranked, relevant)
		totalNDCG += ndcg(ranked, relevant, 3)
	}
	n := float64(len(embeddings))
	if totalRecall/n != 1.0 {
		t.Fatalf("Recall@3 = %.3f, want 1.0", totalRecall/n)
	}
	if totalPrecision/n != 1.0/3.0 {
		t.Fatalf("Precision@3 = %.3f, want %.3f", totalPrecision/n, 1.0/3.0)
	}
	if totalMRR/n != 1.0 {
		t.Fatalf("MRR = %.3f, want 1.0", totalMRR/n)
	}
	if totalNDCG/n != 1.0 {
		t.Fatalf("nDCG@3 = %.3f, want 1.0", totalNDCG/n)
	}
}

func saveDogChunk(t *testing.T, st *store.Store, id string, i int, e []float32) {
	t.Helper()
	scope := store.Scope{ID: "repo"}
	saveDoc(t, st, id, scope, store.Chunk{ID: id + "#0", Content: "document " + id, Embedding: e})
}
