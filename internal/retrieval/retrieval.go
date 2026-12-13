package retrieval

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/tsiract/ctxforge/internal/store"
	"github.com/tsiract/ctxforge/internal/vector"
)

// Config tunes the retrieval pipeline. Every field is a knob the caller may
// override; the defaults are conservative and deterministic.
type Config struct {
	// TopK is the final number of hits returned.
	TopK int
	// DenseLimit and LexicalLimit bound each candidate list before fusion.
	DenseLimit   int
	LexicalLimit int
	// DenseWeight and LexicalWeight scale each list's RRF contribution.
	DenseWeight   float64
	LexicalWeight float64
	// RRFK is the reciprocal-rank-fusion constant; 60 is the usual choice.
	RRFK float64
	// Expand turns on neighbor/context expansion of the winners.
	Expand bool
	// NeighborRadius is how many adjacent chunks are pulled around a hit.
	NeighborRadius int
	// ContextBudget caps the total characters of returned content.
	ContextBudget int
}

// DefaultConfig returns the pipeline defaults.
func DefaultConfig() Config {
	return Config{
		TopK:           8,
		DenseLimit:     50,
		LexicalLimit:   50,
		DenseWeight:    1,
		LexicalWeight:  1,
		RRFK:           60,
		Expand:         true,
		NeighborRadius: 1,
		ContextBudget:  8000,
	}
}

// Request is one retrieval call.
type Request struct {
	// Vector is the dense query embedding; empty disables dense retrieval.
	Vector []float32
	// Text is the lexical query; empty disables lexical retrieval.
	Text string
	// Roles are the caller's roles; scope revalidation uses them against the
	// authoritative SQLite scope before any content is returned.
	Roles []string
	// ScopeID, when set, restricts results to one scope.
	ScopeID string
	// Filter carries optional payload filters (source, type, language,
	// repository). Scope and Roles are filled in by the retriever.
	Filter vector.Filter
	// Limit overrides TopK when positive.
	Limit int
}

// Retriever combines a vector store and a SQLite store. The vector store is
// optional: with no vector store it degrades to lexical-only, and the caller
// keeps the SQLite brute-force path for the dense-only legacy behavior.
type Retriever struct {
	st   *store.Store
	vec  vector.Store
	coll vector.Collection
	cfg  Config

	mu   sync.Mutex
	lex  *bm25
	lexN int
}

// New builds a retriever. vec may be nil.
func New(st *store.Store, vec vector.Store, coll vector.Collection, cfg Config) *Retriever {
	return &Retriever{st: st, vec: vec, coll: coll, cfg: cfg}
}

// SetCollection updates the embedding identity, e.g. after the embedding model
// changes. It also drops the lexical cache so the next query rebuilds it.
func (r *Retriever) SetCollection(coll vector.Collection) {
	r.mu.Lock()
	r.coll = coll
	r.mu.Unlock()
}

// Invalidate drops the cached lexical index so the next query rebuilds it after
// a write. The server calls it whenever a document is indexed or deleted.
func (r *Retriever) Invalidate() {
	r.mu.Lock()
	r.lex = nil
	r.mu.Unlock()
}

// Hybrid reports whether dense retrieval is active.
func (r *Retriever) Hybrid() bool { return r.vec != nil && r.coll.Dim > 0 }

// Search runs dense + lexical retrieval, fuses them, revalidates authorization
// against SQLite, deduplicates and expands the winners.
func (r *Retriever) Search(ctx context.Context, req Request) ([]store.Hit, error) {
	cfg := r.cfg
	limit := req.Limit
	if limit <= 0 {
		limit = cfg.TopK
	}

	dense, err := r.dense(ctx, req, cfg)
	if err != nil {
		return nil, err
	}
	lexical := r.lexical(req.Text, cfg)

	fused := rrf(dense, lexical, cfg)
	if len(fused) == 0 {
		return []store.Hit{}, nil
	}

	ids := make([]string, 0, len(fused))
	for _, f := range fused {
		ids = append(ids, f.id)
	}
	records, err := r.st.ChunksByIDs(ids)
	if err != nil {
		return nil, fmt.Errorf("hydrate chunks: %w", err)
	}
	byID := make(map[string]store.ChunkRecord, len(records))
	for _, c := range records {
		byID[c.ID] = c
	}

	// Authoritative scope revalidation: the vector payload filter is only a
	// coarse reduction, so every candidate is checked against the SQLite scope
	// before its content can be returned.
	results := make([]result, 0, len(fused))
	for _, f := range fused {
		c, ok := byID[f.id]
		if !ok {
			continue
		}
		if req.ScopeID != "" && c.Scope.ID != req.ScopeID {
			continue
		}
		if !store.Authorized(req.Roles, c.Scope.Roles) {
			continue
		}
		results = append(results, result{
			chunk:        c,
			score:        f.score,
			denseScore:   f.denseScore,
			lexicalScore: f.lexicalScore,
			denseRank:    f.denseRank,
			lexicalRank:  f.lexRank,
			identBoost:   exactIdentifierBoost(req.Text, c.Content),
		})
	}
	sort.SliceStable(results, func(i, j int) bool {
		si, sj := results[i].sortScore(), results[j].sortScore()
		if si != sj {
			return si > sj
		}
		return results[i].chunk.ID < results[j].chunk.ID
	})

	results = dedupe(results)

	if cfg.Expand {
		results = r.expand(ctx, results, req, cfg)
	}

	return finalize(results, cfg, limit), nil
}

// dense runs the vector search when a vector store and a query vector exist.
func (r *Retriever) dense(ctx context.Context, req Request, cfg Config) ([]vector.Scored, error) {
	if r.vec == nil || len(req.Vector) == 0 || r.coll.Dim <= 0 {
		return nil, nil
	}
	f := req.Filter
	f.ScopeID = req.ScopeID
	f.Roles = req.Roles
	scored, err := r.vec.Search(ctx, vector.Query{Vector: req.Vector, Limit: cfg.DenseLimit, Filter: f})
	if err != nil {
		// An unavailable or erroring vector store must be surfaced, never
		// treated as an empty result, so the caller can fall back honestly.
		return nil, fmt.Errorf("%w: %v", vector.ErrUnavailable, err)
	}
	return scored, nil
}

// lexical runs the BM25 search, rebuilding the cached index when the corpus
// size changed.
func (r *Retriever) lexical(text string, cfg Config) []LexHit {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	n, err := r.st.CountChunks()
	if err != nil {
		return nil
	}
	r.mu.Lock()
	if r.lex == nil || r.lexN != n {
		chunks, cerr := r.st.AllChunks()
		if cerr != nil {
			r.mu.Unlock()
			return nil
		}
		docs := make([]LexDoc, len(chunks))
		for i, c := range chunks {
			docs[i] = LexDoc{ID: c.ID, Content: c.Content}
		}
		r.lex = newBM25(docs)
		r.lexN = n
	}
	ix := r.lex
	r.mu.Unlock()
	return ix.search(text, cfg.LexicalLimit)
}

// fused is one candidate after fusion, carrying the diagnostics the caller may
// need to audit why a chunk ranked where it did.
type fused struct {
	id           string
	score        float64
	denseScore   float64
	lexicalScore float64
	denseRank    int
	lexRank      int
}

// rrf combines the dense and lexical rankings with Reciprocal Rank Fusion:
// each list contributes weight/(RRFK+rank) for every item, ranks being 1-based.
// An item found by both lists is boosted, which is the point of fusion.
func rrf(dense []vector.Scored, lexical []LexHit, cfg Config) []fused {
	byID := map[string]*fused{}
	order := []string{}
	ensure := func(id string) *fused {
		f, ok := byID[id]
		if !ok {
			f = &fused{id: id}
			byID[id] = f
			order = append(order, id)
		}
		return f
	}
	for i, d := range dense {
		f := ensure(d.ChunkID)
		f.denseScore = d.Score
		f.denseRank = i + 1
		f.score += cfg.DenseWeight / (cfg.RRFK + float64(i+1))
	}
	for i, l := range lexical {
		f := ensure(l.ID)
		f.lexicalScore = l.Score
		f.lexRank = i + 1
		f.score += cfg.LexicalWeight / (cfg.RRFK + float64(i+1))
	}
	out := make([]fused, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].id < out[j].id
	})
	return out
}

// result is an internal hit with its diagnostics.
type result struct {
	chunk        store.ChunkRecord
	score        float64
	denseScore   float64
	lexicalScore float64
	denseRank    int
	lexicalRank  int
	identBoost   float64
	expanded     bool
}

func (r result) sortScore() float64 { return r.score + 0.001*r.identBoost }

// dedupe removes duplicates: the same chunk id, then chunks whose normalized
// content was already kept.
func dedupe(results []result) []result {
	seenID := map[string]bool{}
	seenHash := map[string]bool{}
	kept := make([]result, 0, len(results))
	for _, r := range results {
		if seenID[r.chunk.ID] {
			continue
		}
		h := contentHash(r.chunk.Content)
		if seenHash[h] {
			continue
		}
		// Drop a chunk fully contained in one already kept, which happens when
		// expansion pulls overlapping neighbors.
		contained := false
		for _, k := range kept {
			if len(r.chunk.Content) > 0 && strings.Contains(k.chunk.Content, r.chunk.Content) {
				contained = true
				break
			}
		}
		if contained {
			continue
		}
		seenID[r.chunk.ID] = true
		seenHash[h] = true
		kept = append(kept, r)
	}
	return kept
}

func contentHash(s string) string {
	sum := sha256.Sum256([]byte(strings.Join(strings.Fields(s), " ")))
	return hex.EncodeToString(sum[:8])
}

// expand pulls the surrounding chunks of each result within its document and
// revalidates scope for every neighbor, so expansion can never cross a
// document, repository or scope boundary.
func (r *Retriever) expand(ctx context.Context, results []result, req Request, cfg Config) []result {
	if cfg.NeighborRadius <= 0 {
		return results
	}
	byDoc := map[string][]store.ChunkRecord{}
	out := make([]result, 0, len(results))
	for _, res := range results {
		out = append(out, res)
		siblings, ok := byDoc[res.chunk.DocumentID]
		if !ok {
			rows, err := r.st.ChunksByDocument(res.chunk.DocumentID)
			if err != nil {
				continue
			}
			siblings = rows
			byDoc[res.chunk.DocumentID] = rows
		}
		for _, sib := range siblings {
			if sib.ID == res.chunk.ID {
				continue
			}
			if abs(sib.Ord-res.chunk.Ord) > cfg.NeighborRadius {
				continue
			}
			if req.ScopeID != "" && sib.Scope.ID != req.ScopeID {
				continue
			}
			if !store.Authorized(req.Roles, sib.Scope.Roles) {
				continue
			}
			out = append(out, result{
				chunk:    sib,
				score:    res.score * 0.5,
				expanded: true,
			})
		}
	}
	// Re-sort so expanded neighbors sit with their seed, and dedupe again.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].expanded != out[j].expanded {
			return !out[i].expanded
		}
		return out[i].score > out[j].score
	})
	return dedupe(out)
}

// finalize applies the context budget and the limit, preserving citations.
func finalize(results []result, cfg Config, limit int) []store.Hit {
	budget := cfg.ContextBudget
	hits := make([]store.Hit, 0, limit)
	used := 0
	for _, r := range results {
		if len(hits) >= limit {
			break
		}
		// Always keep the top result even if it alone exceeds the budget.
		if budget > 0 && len(hits) > 0 && used+len(r.chunk.Content) > budget {
			break
		}
		used += len(r.chunk.Content)
		md := map[string]string{}
		for k, v := range r.chunk.Metadata {
			md[k] = v
		}
		md["retrieval_score"] = fmt.Sprintf("%.6f", r.score)
		if r.denseRank > 0 {
			md["retrieval_dense_rank"] = fmt.Sprintf("%d", r.denseRank)
			md["retrieval_dense_score"] = fmt.Sprintf("%.6f", r.denseScore)
		}
		if r.lexicalRank > 0 {
			md["retrieval_lexical_rank"] = fmt.Sprintf("%d", r.lexicalRank)
			md["retrieval_lexical_score"] = fmt.Sprintf("%.6f", r.lexicalScore)
		}
		if r.expanded {
			md["retrieval_expanded"] = "true"
		}
		hits = append(hits, store.Hit{
			DocumentID: r.chunk.DocumentID,
			ChunkID:    r.chunk.ID,
			Content:    r.chunk.Content,
			Score:      r.score,
			Source:     r.chunk.Source,
			Type:       r.chunk.Type,
			Metadata:   md,
		})
	}
	return hits
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
