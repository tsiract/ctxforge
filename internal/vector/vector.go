// Package vector is the local vector-database abstraction for the RAG pipeline.
//
// SQLite stays the authoritative store: it holds documents, chunks, source
// content, scope metadata and provenance. A vector store (Qdrant, see
// qdrant.go) holds only the dense embeddings and a small payload — the chunk
// identifier and the fields a filter needs — so a hit can be looked back up in
// SQLite. It is a rebuildable cache: losing it never loses knowledge, and no
// entire application database is duplicated into it.
//
// The abstraction stays deliberately small so the pipeline depends on an
// interface, not on Qdrant, and a test can substitute an in-memory store.
package vector

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
)

// Distance is a vector similarity metric.
type Distance string

const (
	// Cosine is the default metric; the legacy SQLite search also ranks by it.
	Cosine Distance = "cosine"
	// Dot is the raw inner product.
	Dot Distance = "dot"
	// Euclid is Euclidean distance.
	Euclid Distance = "euclid"
)

// ErrUnavailable reports that the backend could not be reached. Callers use it
// to fall back explicitly rather than treating an outage as an empty result.
var ErrUnavailable = errors.New("vector store unavailable")

// ErrNotReady reports that Ensure has not run, so the collection is unknown.
var ErrNotReady = errors.New("vector store collection is not initialized")

// Collection identifies the embedding space a store serves. Name, Dim, Model
// and Version travel together, so a change of embedding model or dimension
// targets a different collection instead of mixing incompatible vectors.
type Collection struct {
	Name     string
	Dim      int
	Distance Distance
	Model    string
	Version  int
}

// Payload is the filterable metadata stored beside each vector. It carries the
// chunk identifier and only what a filter or a lookup needs; the authoritative
// chunk content stays in SQLite.
type Payload struct {
	ChunkID    string
	DocumentID string
	ScopeID    string
	ScopeRoles []string
	Source     string
	Type       string
	Language   string
	Repository string
}

// Point is one vector and its payload.
type Point struct {
	ID      string
	Vector  []float32
	Payload Payload
}

// Filter narrows a search. An empty field does not constrain. Roles follows the
// same rule as the SQLite search: an empty role list matches only public
// points, and a non-empty list matches points whose scope is public or shares a
// role. The vector filter only reduces candidates; the caller revalidates the
// authoritative scope against SQLite before returning content.
type Filter struct {
	ScopeID    string
	Roles      []string
	Source     string
	Type       string
	Language   string
	Repository string
	// Exclude lists point ids already consumed, so a fusion pass can ask for
	// more without repeating them.
	Exclude []string
}

// Query is a vector search request.
type Query struct {
	Vector []float32
	Limit  int
	Filter Filter
}

// Scored is one search hit returned by a vector store. ChunkID is the
// authoritative chunk identifier read from the payload.
type Scored struct {
	ID      string
	ChunkID string
	Score   float64
}

// Store is the vector-database abstraction.
type Store interface {
	// Ensure makes the collection exist with the given shape and payload
	// indexes, creating it when missing and verifying it when present.
	Ensure(ctx context.Context, c Collection) error
	// Health reports whether the backend is reachable.
	Health(ctx context.Context) error
	// Upsert writes points, replacing any point with the same id.
	Upsert(ctx context.Context, points []Point) error
	// Search returns the nearest points to q, honoring the filter.
	Search(ctx context.Context, q Query) ([]Scored, error)
	// Delete removes points by id.
	Delete(ctx context.Context, ids []string) error
	// DeleteByDocument removes every point of a document.
	DeleteByDocument(ctx context.Context, documentID string) error
	// Count reports how many points the collection holds.
	Count(ctx context.Context) (int, error)
	// Close releases the connection.
	Close() error
}

// PointID is the deterministic vector-store point id for a chunk id. It is a
// UUID derived from the chunk id with SHA-256, so re-indexing a chunk
// overwrites its existing point instead of creating a duplicate and the mapping
// survives a rebuild of the collection. The chunk id itself rides in the
// payload, so the round trip is lossless.
func PointID(chunkID string) string {
	sum := sha256.Sum256([]byte("ctxforge-vector\x00" + chunkID))
	var b [16]byte
	copy(b[:], sum[:16])
	b[6] = (b[6] & 0x0f) | 0x80 // version 8: a custom, deterministic UUID
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// CollectionName derives a stable collection name from the embedding identity.
// A different model, dimension or schema version yields a different name, so
// incompatible vectors can never share a collection.
func CollectionName(model string, dim, version int) string {
	return fmt.Sprintf("ctxforge_%s_%d_v%d", slug(model), dim, version)
}

// slug reduces a model name to the character set a Qdrant collection accepts.
func slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "default"
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_")
}
