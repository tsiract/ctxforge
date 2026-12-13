package rag

import (
	"context"
	"fmt"
	"time"

	"github.com/tsiract/ctxforge/internal/store"
	"github.com/tsiract/ctxforge/internal/vector"
)

// Vector-sync states recorded on each document. A write resets a document to
// Pending, a successful upsert marks it Synced, and a failure marks it Error so
// a later pass retries it.
const (
	VectorPending = "pending"
	VectorSynced  = "synced"
	VectorError   = "error"
)

// SyncOptions tune one migration pass.
type SyncOptions struct {
	// BatchSize caps how many points are sent in one upsert. Zero uses a
	// sensible default so a huge document does not build one giant request.
	BatchSize int
	// MaxDocuments bounds how many documents one pass handles; zero means all.
	// A bounded pass keeps an interactive run responsive and is resumable.
	MaxDocuments int
}

// MigrationReport summarizes one Sync pass. Failures is never silently empty:
// every document that could not be synced is reported with its reason.
type MigrationReport struct {
	Scanned         int      `json:"scanned"`
	DocumentsSynced int      `json:"documents_synced"`
	PointsUpserted  int      `json:"points_upserted"`
	SkippedChunks   int      `json:"skipped_chunks"`
	Failures        []string `json:"failures,omitempty"`
	// SQLiteChunks and VectorCount are the counts used by Verify when a full
	// pass completes.
	SQLiteChunks int    `json:"sqlite_chunks"`
	VectorCount  int    `json:"vector_count"`
	DurationSecs string `json:"duration"`
}

// Sync moves embeddings from SQLite into the vector store. SQLite stays
// authoritative; the vector store is a rebuildable cache whose payload holds
// only the chunk id and the filter fields. The pass is resumable (only
// pending/error documents are read, and each is marked done as it completes)
// and idempotent (point ids are deterministic, and a document's stale points
// are cleared before its current ones are written).
type Sync struct {
	store *store.Store
	vec   vector.Store
	coll  vector.Collection
}

// NewSync builds a sync between a SQLite store and a vector store. coll carries
// the embedding identity (name, dim, model, version) so an incompatible model
// writes to a different collection instead of corrupting this one.
func NewSync(st *store.Store, vec vector.Store, coll vector.Collection) *Sync {
	return &Sync{store: st, vec: vec, coll: coll}
}

// Ensure makes the collection exist with the right shape and payload indexes.
func (s *Sync) Ensure(ctx context.Context) error {
	return s.vec.Ensure(ctx, s.coll)
}

// Migrate reads the pending/error documents, upserts their chunks' existing
// embeddings (never regenerating them), and marks each document synced. It
// stops early on a context cancellation and returns what it did, so a rerun
// resumes exactly where it left off.
func (s *Sync) Migrate(ctx context.Context, opts SyncOptions) (MigrationReport, error) {
	start := time.Now()
	batch := opts.BatchSize
	if batch <= 0 {
		batch = 256
	}
	if err := s.Ensure(ctx); err != nil {
		return MigrationReport{}, err
	}
	rep := MigrationReport{Failures: []string{}}
	// Error documents are retried alongside pending ones so a failed pass
	// recovers without manual intervention.
	todo := make([]store.DocumentInfo, 0)
	for _, status := range []string{VectorPending, VectorError} {
		docs, err := s.store.DocumentsByVectorStatus(status)
		if err != nil {
			return rep, err
		}
		todo = append(todo, docs...)
	}
	for _, doc := range todo {
		if err := ctx.Err(); err != nil {
			rep.SQLiteChunks, _ = s.store.CountChunks()
			rep.DurationSecs = time.Since(start).Round(time.Millisecond).String()
			return rep, err
		}
		if opts.MaxDocuments > 0 && rep.Scanned >= opts.MaxDocuments {
			break
		}
		rep.Scanned++
		n, skipped, err := s.syncDocument(ctx, doc.ID, batch)
		if err != nil {
			rep.Failures = append(rep.Failures, fmt.Sprintf("%s: %v", doc.ID, err))
			if serr := s.store.SetDocumentVectorStatus(doc.ID, VectorError, time.Now().UTC().Format(time.RFC3339)); serr != nil {
				rep.Failures = append(rep.Failures, fmt.Sprintf("%s: mark error: %v", doc.ID, serr))
			}
			continue
		}
		rep.PointsUpserted += n
		rep.SkippedChunks += skipped
		rep.DocumentsSynced++
		if err := s.store.SetDocumentVectorStatus(doc.ID, VectorSynced, time.Now().UTC().Format(time.RFC3339)); err != nil {
			rep.Failures = append(rep.Failures, fmt.Sprintf("%s: mark synced: %v", doc.ID, err))
		}
	}
	rep.SQLiteChunks, _ = s.store.CountChunks()
	rep.VectorCount, _ = s.vec.Count(ctx)
	rep.DurationSecs = time.Since(start).Round(time.Millisecond).String()
	return rep, nil
}

// Document syncs a single document, used right after indexing so a new
// document is searchable immediately. It marks the document synced on success
// or error on failure, exactly like a full pass, so a later migration recovers
// it.
func (s *Sync) Document(ctx context.Context, docID string, batch int) (int, error) {
	if err := s.Ensure(ctx); err != nil {
		return 0, err
	}
	if batch <= 0 {
		batch = 256
	}
	n, _, err := s.syncDocument(ctx, docID, batch)
	if err != nil {
		_ = s.store.SetDocumentVectorStatus(docID, VectorError, time.Now().UTC().Format(time.RFC3339))
		return 0, err
	}
	if err := s.store.SetDocumentVectorStatus(docID, VectorSynced, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return n, err
	}
	return n, nil
}

// syncDocument clears a document's stale points and upserts its current chunks.
// A chunk whose stored embedding is missing or the wrong dimension is counted
// as skipped and reported by the caller through SkippedChunks, never silently
// dropped: the document is still marked synced because its good chunks are in.
func (s *Sync) syncDocument(ctx context.Context, docID string, batch int) (upserted, skipped int, err error) {
	chunks, err := s.store.ChunksByDocument(docID)
	if err != nil {
		return 0, 0, err
	}
	// Clear stale points first: a document that shrank must not leave orphan
	// vectors for chunk ids it no longer has.
	if err := s.vec.DeleteByDocument(ctx, docID); err != nil {
		return 0, 0, err
	}
	points := make([]vector.Point, 0, batch)
	flush := func() error {
		if len(points) == 0 {
			return nil
		}
		if err := s.vec.Upsert(ctx, points); err != nil {
			return err
		}
		upserted += len(points)
		points = points[:0]
		return nil
	}
	for _, c := range chunks {
		if len(c.Embedding) != s.coll.Dim {
			skipped++
			continue
		}
		points = append(points, vector.Point{
			ID:      vector.PointID(c.ID),
			Vector:  c.Embedding,
			Payload: payloadOf(c),
		})
		if len(points) >= batch {
			if err := flush(); err != nil {
				return upserted, skipped, err
			}
		}
	}
	if err := flush(); err != nil {
		return upserted, skipped, err
	}
	return upserted, skipped, nil
}

// payloadOf maps a stored chunk to the vector payload. It carries the chunk id
// and the filter fields only; content stays in SQLite and is fetched after the
// search.
func payloadOf(c store.ChunkRecord) vector.Payload {
	return vector.Payload{
		ChunkID:    c.ID,
		DocumentID: c.DocumentID,
		ScopeID:    c.Scope.ID,
		ScopeRoles: c.Scope.Roles,
		Source:     c.Source,
		Type:       c.Type,
		Language:   c.Metadata["language"],
		Repository: c.Metadata["repository"],
	}
}

// VerifyResult reports a migration check.
type VerifyResult struct {
	SQLiteChunks int      `json:"sqlite_chunks"`
	VectorCount  int      `json:"vector_count"`
	Match        bool     `json:"match"`
	SampleMissed []string `json:"sample_missed,omitempty"`
}

// Verify compares the vector count with the authoritative SQLite count and
// checks that a sample of chunk ids round-trips through the vector store. A
// mismatch is reported, not hidden, so a caller can decide whether to trust the
// index or keep the SQLite embeddings.
func (s *Sync) Verify(ctx context.Context, sample int) (VerifyResult, error) {
	sqliteCount, err := s.store.CountChunks()
	if err != nil {
		return VerifyResult{}, err
	}
	vecCount, err := s.vec.Count(ctx)
	if err != nil {
		return VerifyResult{}, err
	}
	res := VerifyResult{SQLiteChunks: sqliteCount, VectorCount: vecCount, Match: sqliteCount == vecCount}
	if sample <= 0 {
		sample = 5
	}
	chunks, err := s.store.AllChunks()
	if err != nil {
		return res, err
	}
	step := 1
	if len(chunks) > sample {
		step = len(chunks) / sample
	}
	ids := []string{}
	for i := 0; i < len(chunks) && len(ids) < sample; i += step {
		ids = append(ids, chunks[i].ID)
	}
	// A sampled chunk must be retrievable: querying its own embedding must
	// return it among the nearest points.
	for _, c := range chunks {
		if len(ids) == 0 {
			break
		}
		if c.ID != ids[0] || len(c.Embedding) != s.coll.Dim {
			continue
		}
		hits, err := s.vec.Search(ctx, vector.Query{Vector: c.Embedding, Limit: 5})
		if err != nil {
			return res, err
		}
		found := false
		for _, h := range hits {
			if h.ChunkID == ids[0] {
				found = true
			}
		}
		if !found {
			res.SampleMissed = append(res.SampleMissed, ids[0])
		}
		ids = ids[1:]
	}
	if len(res.SampleMissed) > 0 {
		res.Match = false
	}
	return res, nil
}

// DeleteDocument removes a document's vectors before its SQLite rows so the
// index never references content that no longer exists.
func (s *Sync) DeleteDocument(ctx context.Context, id string) error {
	if err := s.vec.DeleteByDocument(ctx, id); err != nil {
		return err
	}
	return s.store.DeleteDocument(id)
}
