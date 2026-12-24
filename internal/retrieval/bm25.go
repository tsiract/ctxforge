// Package retrieval is the query side of the RAG pipeline. It fuses a dense
// (vector) ranking with a lexical (BM25) ranking using Reciprocal Rank Fusion,
// revalidates authorization against the authoritative SQLite scope, deduplicates
// overlapping content, and expands the winners with their surrounding context.
//
// It is deliberately free of any LLM call: retrieval stays deterministic and
// fast, and the caller decides what to do with the returned hits.
package retrieval

import (
	"math"
	"sort"
	"strings"

	"github.com/tsiract/ctxforge/internal/similar"
)

// bm25 is a genuine chunk-level BM25 index (Okapi BM25, k1=1.2, b=0.75 by
// default). It is built from the chunk text stored in SQLite; it is not the
// file-level feature-hashing TF-IDF in internal/similar, which exists for a
// different purpose. Tokenization is shared with similar so identifiers are
// split the same way.
type bm25 struct {
	ids     []string
	docLen  []int
	avgLen  float64
	posting map[string][]posting // term -> postings
	k1      float64
	b       float64
}

type posting struct {
	doc int
	tf  int
}

// newBM25 builds the index from chunk id/content pairs.
func newBM25(docs []LexDoc) *bm25 {
	ix := &bm25{
		ids:     make([]string, len(docs)),
		docLen:  make([]int, len(docs)),
		posting: map[string][]posting{},
		k1:      1.2,
		b:       0.75,
	}
	total := 0
	for i, d := range docs {
		ix.ids[i] = d.ID
		tokens := similar.Tokenize(d.Content)
		ix.docLen[i] = len(tokens)
		total += len(tokens)
		counts := map[string]int{}
		for _, t := range tokens {
			counts[t]++
		}
		for term, tf := range counts {
			ix.posting[term] = append(ix.posting[term], posting{doc: i, tf: tf})
		}
	}
	if len(docs) > 0 {
		ix.avgLen = float64(total) / float64(len(docs))
	}
	return ix
}

// LexDoc is one document in the lexical index.
type LexDoc struct {
	ID      string
	Content string
}

// Hit is one lexical result.
type LexHit struct {
	ID    string
	Score float64
}

// search returns the top-limit chunks by BM25 score. Ties break by chunk id so
// the ranking is deterministic.
func (ix *bm25) search(text string, limit int) []LexHit {
	if ix == nil || len(ix.ids) == 0 || limit <= 0 {
		return nil
	}
	terms := dedupeStrings(similar.Tokenize(text))
	if len(terms) == 0 {
		return nil
	}
	n := float64(len(ix.ids))
	scores := map[int]float64{}
	for _, term := range terms {
		postings := ix.posting[term]
		if len(postings) == 0 {
			continue
		}
		df := float64(len(postings))
		idf := math.Log(1 + (n-df+0.5)/(df+0.5))
		for _, p := range postings {
			dl := float64(ix.docLen[p.doc])
			tf := float64(p.tf)
			denom := tf + ix.k1*(1-ix.b+ix.b*dl/ix.avgLen)
			if denom == 0 {
				continue
			}
			scores[p.doc] += idf * (tf * (ix.k1 + 1)) / denom
		}
	}
	hits := make([]LexHit, 0, len(scores))
	for doc, s := range scores {
		hits = append(hits, LexHit{ID: ix.ids[doc], Score: s})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].ID < hits[j].ID
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

func dedupeStrings(terms []string) []string {
	seen := map[string]bool{}
	out := terms[:0]
	for _, t := range terms {
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// exactIdentifierBoost raises a query token that appears verbatim as an
// identifier in a chunk, so an exact symbol lookup beats a fuzzy match. It is a
// deterministic post-lexical nudge, not a model.
func exactIdentifierBoost(query string, content string) float64 {
	ids := identifierTokens(query)
	if len(ids) == 0 {
		return 0
	}
	hits := 0
	for _, id := range ids {
		if strings.Contains(content, id) {
			hits++
		}
	}
	return float64(hits) / float64(len(ids))
}

// identifierTokens extracts the query's word-like tokens that look like
// identifiers (they contain an underscore or an interior capital), so an exact
// code symbol such as "DeleteDocument" or "point_id" is recognized.
func identifierTokens(query string) []string {
	out := []string{}
	for _, raw := range strings.FieldsFunc(query, func(r rune) bool { return !isIdentifierRune(r) }) {
		if len(raw) < 3 {
			continue
		}
		if strings.ContainsAny(raw, "_-") || hasInteriorUpper(raw) {
			out = append(out, raw)
		}
	}
	return out
}

// isIdentifierRune reports whether r may appear inside an identifier token.
func isIdentifierRune(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
		return true
	default:
		return false
	}
}

func hasInteriorUpper(s string) bool {
	for i := 1; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			return true
		}
	}
	return false
}
