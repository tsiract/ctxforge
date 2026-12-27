package retrieval

import (
	"context"
	"strconv"
	"sync"

	"github.com/tsiract/ctxforge/internal/store"
	"github.com/tsiract/ctxforge/internal/vector"
)

// SchemaVersion is the vector payload/collection layout version. It is part of
// the collection name, so a payload change targets a fresh collection instead
// of mixing records written by different code.
const SchemaVersion = 1

// Searcher is the single retrieval entry point shared by the HTTP API, the MCP
// server and the CLI. It owns the vector store (optional) and the retriever,
// and it degrades explicitly: when the vector store is unavailable it answers
// from the SQLite brute-force path and reports that it did.
type Searcher struct {
	st    *store.Store
	vec   vector.Store
	cfg   Config
	model func() string

	mu   sync.Mutex
	r    *Retriever
	lexR *Retriever
	coll vector.Collection
}

// NewSearcher builds a searcher. vec may be nil, in which case every query uses
// the SQLite brute-force path (the legacy behavior). model reports the current
// embedding model, which selects the collection.
func NewSearcher(st *store.Store, vec vector.Store, cfg Config, model func() string) *Searcher {
	if cfg.TopK <= 0 {
		cfg = DefaultConfig()
	}
	return &Searcher{st: st, vec: vec, cfg: cfg, model: model}
}

// VectorEnabled reports whether a vector store is configured.
func (s *Searcher) VectorEnabled() bool { return s.vec != nil }

// Vector returns the vector store (may be nil).
func (s *Searcher) Vector() vector.Store { return s.vec }

// resolvedCollection computes the embedding collection from the current model
// and the dimension learned from stored data. It reports false when the
// dimension is not yet known (no embedded chunk), so the caller stays on the
// SQLite path until there is something to index.
func (s *Searcher) resolvedCollection() (vector.Collection, bool) {
	model := "nomic-embed-text"
	if s.model != nil && s.model() != "" {
		model = s.model()
	}
	dim := 0
	if v, err := s.st.GetKV("embeddingDim", ""); err == nil && v != "" {
		dim, _ = strconv.Atoi(v)
	}
	if dim <= 0 {
		if d, err := s.st.EmbeddingDim(); err == nil {
			dim = d
		}
	}
	if dim <= 0 {
		return vector.Collection{}, false
	}
	return vector.Collection{
		Name:     vector.CollectionName(model, dim, SchemaVersion),
		Dim:      dim,
		Distance: vector.Cosine,
		Model:    model,
		Version:  SchemaVersion,
	}, true
}

// Collection returns the resolved embedding collection.
func (s *Searcher) Collection() (vector.Collection, bool) { return s.resolvedCollection() }

// Ensure primes the vector collection (creates it when missing, verifies it
// when present) so a subsequent Search uses the dense index instead of
// degrading to the SQLite path. It is a no-op when the vector store is disabled
// or no collection can be resolved yet (nothing embedded). A failure is not
// fatal: Search still degrades and reports it, so callers may treat this as
// best-effort priming.
func (s *Searcher) Ensure(ctx context.Context) error {
	if s.vec == nil {
		return nil
	}
	coll, ok := s.resolvedCollection()
	if !ok {
		return nil
	}
	return s.vec.Ensure(ctx, coll)
}

// DropDocument removes a document's vectors so a deleted document leaves no
// stale points. It is a no-op when the vector store is disabled.
func (s *Searcher) DropDocument(ctx context.Context, documentID string) error {
	if s.vec == nil {
		return nil
	}
	coll, ok := s.resolvedCollection()
	if !ok {
		return nil
	}
	if err := s.vec.Ensure(ctx, coll); err != nil {
		return err
	}
	return s.vec.DeleteByDocument(ctx, documentID)
}

// retriever returns the retriever bound to the given collection, rebinding it
// when the collection changed (e.g. the embedding model was switched).
func (s *Searcher) retriever(coll vector.Collection) *Retriever {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.r == nil && s.vec != nil {
		s.r = New(s.st, s.vec, coll, s.cfg)
	}
	// A collection change (different model/dim) targets a different index, so
	// the lexical cache is dropped too.
	if s.r != nil && s.coll.Name != coll.Name {
		s.r.Invalidate()
	}
	if s.r != nil {
		s.r.SetCollection(coll)
	}
	s.coll = coll
	return s.r
}

// Invalidate drops the cached lexical index after a write.
func (s *Searcher) Invalidate() {
	s.mu.Lock()
	r := s.r
	lr := s.lexR
	s.mu.Unlock()
	if r != nil {
		r.Invalidate()
	}
	if lr != nil {
		lr.Invalidate()
	}
}

// lexicalRetriever returns the retriever used when a query has no dense vector
// (the embedder was unavailable). It is bound to no vector store, so it can
// only answer lexically — the honest fallback that keeps a keyword query
// working when the embedding provider is down. It is cached so the BM25 index
// is built once per corpus, not once per query.
func (s *Searcher) lexicalRetriever() *Retriever {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lexR == nil {
		s.lexR = New(s.st, nil, vector.Collection{}, s.cfg)
	}
	return s.lexR
}

// Search answers a query. It returns the hits and whether the answer was
// degraded: true when the dense vector index did not contribute — either a
// configured vector store could not be reached, or the query carried no dense
// vector (the embedder was unavailable) and the lexical index answered alone.
// A degraded search is never silently presented as a dense vector search.
func (s *Searcher) Search(ctx context.Context, req Request) (hits []store.Hit, degraded bool, err error) {
	if req.Limit <= 0 {
		req.Limit = s.cfg.TopK
	}
	if s.vec != nil {
		if coll, ok := s.resolvedCollection(); ok {
			r := s.retriever(coll)
			if r != nil {
				h, herr := r.Search(ctx, req)
				if herr == nil {
					return h, len(req.Vector) == 0, nil
				}
				degraded = true
			}
		}
	}
	if len(req.Vector) == 0 {
		// No dense query vector and the hybrid retriever could not answer, so
		// there is nothing for the brute-force path to compare against. Answer
		// lexically instead of failing, so the corpus stays queryable.
		h, herr := s.lexicalRetriever().Search(ctx, req)
		return h, true, herr
	}
	h, err := s.st.Search(req.Vector, req.Roles, req.Limit)
	return h, degraded, err
}
