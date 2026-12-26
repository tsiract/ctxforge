package vector

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/qdrant/go-client/qdrant"
)

// payloadIndexes are the fields Filter can constrain. They are indexed before
// any vector is ingested so filtering stays cheap. scope_roles is included
// because roles filtering reads it; the rest mirror the documented filters.
var payloadIndexes = []string{
	"chunk_id", "document_id", "scope_id", "scope_roles",
	"source", "type", "language", "repository",
}

// QdrantConfig configures a Qdrant-backed store. It points at a local,
// self-hosted Qdrant; nothing here is a hosted service.
type QdrantConfig struct {
	Host   string
	Port   int
	APIKey string
	UseTLS bool
}

// Qdrant is a vector.Store backed by a Qdrant server over gRPC.
type Qdrant struct {
	client     *qdrant.Client
	collection string
	dim        int
}

// NewQdrant connects to Qdrant. The connection is lazy — the first RPC decides
// reachability — so construction never blocks and a temporarily stopped server
// is reported by Health or the operation that needs it, not here.
func NewQdrant(cfg QdrantConfig) (*Qdrant, error) {
	if cfg.Port == 0 {
		cfg.Port = 6334 // Qdrant's gRPC port; 6333 is the REST/HTTP port.
	}
	client, err := qdrant.NewClient(&qdrant.Config{
		Host:   cfg.Host,
		Port:   cfg.Port,
		APIKey: cfg.APIKey,
		UseTLS: cfg.UseTLS,
		// The go-client cannot read its own version in a dev build, so it would
		// log "client version is not compatible" on every run even against a
		// matching server. The pinned client and server versions are compatible,
		// so skip the (purely advisory) check to keep the CLI output clean.
		SkipCompatibilityCheck: true,
	})
	if err != nil {
		return nil, fmt.Errorf("connect qdrant: %w", err)
	}
	return &Qdrant{client: client}, nil
}

// Ensure creates the collection when missing and verifies it when present,
// then makes sure the payload indexes exist. It is safe to call on every start.
func (q *Qdrant) Ensure(ctx context.Context, c Collection) error {
	if c.Name == "" {
		return errors.New("vector: collection name is empty")
	}
	if c.Dim <= 0 {
		return fmt.Errorf("vector: invalid dimension %d", c.Dim)
	}
	exists, err := q.client.CollectionExists(ctx, c.Name)
	if err != nil {
		return fmt.Errorf("vector: check collection %q: %w", c.Name, err)
	}
	if exists {
		if err := q.verify(ctx, c); err != nil {
			return err
		}
	} else if err := q.client.CreateCollection(ctx, &qdrant.CreateCollection{
		CollectionName: c.Name,
		VectorsConfig: qdrant.NewVectorsConfig(&qdrant.VectorParams{
			Size:     uint64(c.Dim),
			Distance: distanceOf(c.Distance),
		}),
	}); err != nil {
		return fmt.Errorf("vector: create collection %q: %w", c.Name, err)
	}
	q.collection = c.Name
	q.dim = c.Dim
	return q.indexPayloads(ctx)
}

// verify rejects a collection whose dimension differs, so an embedding model
// change can never silently write into an incompatible space.
func (q *Qdrant) verify(ctx context.Context, c Collection) error {
	info, err := q.client.GetCollectionInfo(ctx, c.Name)
	if err != nil {
		return fmt.Errorf("vector: inspect collection %q: %w", c.Name, err)
	}
	got := info.GetConfig().GetParams().GetVectorsConfig().GetParams().GetSize()
	if got != uint64(c.Dim) { //nolint:gosec // c.Dim checked positive above; embedding dims are tiny
		return fmt.Errorf("vector: collection %q has dimension %d, want %d (embedding model changed?)", c.Name, got, c.Dim)
	}
	return nil
}

// indexPayloads creates the keyword indexes the filters rely on. Creating an
// index that already exists is a no-op on the server side.
func (q *Qdrant) indexPayloads(ctx context.Context) error {
	wait := true
	for _, field := range payloadIndexes {
		if _, err := q.client.CreateFieldIndex(ctx, &qdrant.CreateFieldIndexCollection{
			CollectionName: q.collection,
			FieldName:      field,
			FieldType:      qdrant.FieldType_FieldTypeKeyword.Enum(),
			Wait:           &wait,
		}); err != nil {
			return fmt.Errorf("vector: index payload field %q: %w", field, err)
		}
	}
	return nil
}

// Health reports whether Qdrant is reachable.
func (q *Qdrant) Health(ctx context.Context) error {
	if _, err := q.client.HealthCheck(ctx); err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return nil
}

// Upsert writes points, replacing any point with the same deterministic id so a
// repeated index of the same chunk updates in place instead of duplicating.
func (q *Qdrant) Upsert(ctx context.Context, points []Point) error {
	if len(points) == 0 {
		return nil
	}
	if q.collection == "" {
		return ErrNotReady
	}
	ps := make([]*qdrant.PointStruct, 0, len(points))
	for _, p := range points {
		if len(p.Vector) != q.dim {
			return fmt.Errorf("vector: point %s has dimension %d, want %d", p.ID, len(p.Vector), q.dim)
		}
		payload, err := payloadMap(p.Payload)
		if err != nil {
			return fmt.Errorf("vector: payload for %s: %w", p.ID, err)
		}
		ps = append(ps, &qdrant.PointStruct{
			Id:      qdrant.NewID(p.ID),
			Vectors: qdrant.NewVectors(p.Vector...),
			Payload: payload,
		})
	}
	wait := true
	if _, err := q.client.Upsert(ctx, &qdrant.UpsertPoints{
		CollectionName: q.collection,
		Wait:           &wait,
		Points:         ps,
	}); err != nil {
		return fmt.Errorf("vector: upsert %d points: %w", len(ps), err)
	}
	return nil
}

// Search returns the nearest points to q.Vector, honoring q.Filter.
func (q *Qdrant) Search(ctx context.Context, query Query) ([]Scored, error) {
	if q.collection == "" {
		return nil, ErrNotReady
	}
	limit := query.Limit
	if limit <= 0 {
		limit = 10
	}
	req := &qdrant.QueryPoints{
		CollectionName: q.collection,
		Query:          qdrant.NewQuery(query.Vector...),
		Limit:          qdrant.PtrOf(uint64(limit)),
		WithPayload:    qdrant.NewWithPayloadInclude("chunk_id"),
	}
	if f := buildFilter(query.Filter); f != nil {
		req.Filter = f
	}
	pts, err := q.client.Query(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("vector: search: %w", err)
	}
	out := make([]Scored, 0, len(pts))
	for _, p := range pts {
		out = append(out, Scored{
			ID:      pointIDString(p.GetId()),
			ChunkID: payloadString(p.GetPayload(), "chunk_id"),
			Score:   float64(p.GetScore()),
		})
	}
	return out, nil
}

// Delete removes points by id.
func (q *Qdrant) Delete(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if q.collection == "" {
		return ErrNotReady
	}
	pointIDs := make([]*qdrant.PointId, len(ids))
	for i, id := range ids {
		pointIDs[i] = qdrant.NewID(id)
	}
	wait := true
	if _, err := q.client.Delete(ctx, &qdrant.DeletePoints{
		CollectionName: q.collection,
		Wait:           &wait,
		Points:         qdrant.NewPointsSelectorIDs(pointIDs),
	}); err != nil {
		return fmt.Errorf("vector: delete %d points: %w", len(ids), err)
	}
	return nil
}

// DeleteByDocument removes every point whose payload document_id matches, so a
// deleted document leaves no stale vectors behind.
func (q *Qdrant) DeleteByDocument(ctx context.Context, documentID string) error {
	if q.collection == "" {
		return ErrNotReady
	}
	wait := true
	if _, err := q.client.Delete(ctx, &qdrant.DeletePoints{
		CollectionName: q.collection,
		Wait:           &wait,
		Points: qdrant.NewPointsSelectorFilter(&qdrant.Filter{
			Must: []*qdrant.Condition{qdrant.NewMatchKeyword("document_id", documentID)},
		}),
	}); err != nil {
		return fmt.Errorf("vector: delete document %q: %w", documentID, err)
	}
	return nil
}

// Count reports how many points the collection holds.
func (q *Qdrant) Count(ctx context.Context) (int, error) {
	if q.collection == "" {
		return 0, ErrNotReady
	}
	n, err := q.client.Count(ctx, &qdrant.CountPoints{
		CollectionName: q.collection,
		Exact:          qdrant.PtrOf(true),
	})
	if err != nil {
		return 0, fmt.Errorf("vector: count: %w", err)
	}
	if n > uint64(math.MaxInt) {
		return 0, fmt.Errorf("vector: point count %d overflows int", n)
	}
	return int(n), nil
}

// Close releases the gRPC connection.
func (q *Qdrant) Close() error { return q.client.Close() }

// ---- helpers ----

func distanceOf(d Distance) qdrant.Distance {
	switch d {
	case Dot:
		return qdrant.Distance_Dot
	case Euclid:
		return qdrant.Distance_Euclid
	default:
		return qdrant.Distance_Cosine
	}
}

// buildFilter turns a Filter into a Qdrant filter. It returns nil when nothing
// constrains the query, so the request stays unconditional. Authorization is a
// coarse reduction here; the caller revalidates against SQLite.
func buildFilter(f Filter) *qdrant.Filter {
	var must []*qdrant.Condition
	if f.ScopeID != "" {
		must = append(must, qdrant.NewMatchKeyword("scope_id", f.ScopeID))
	}
	for field, value := range map[string]string{
		"source": f.Source, "type": f.Type, "language": f.Language, "repository": f.Repository,
	} {
		if value != "" {
			must = append(must, qdrant.NewMatchKeyword(field, value))
		}
	}
	// Roles: a point is visible when its scope is public or shares a role.
	roleCond := qdrant.NewIsEmpty("scope_roles")
	if len(f.Roles) > 0 {
		roleCond = qdrant.NewFilterAsCondition(&qdrant.Filter{
			Should: []*qdrant.Condition{
				qdrant.NewMatchKeywords("scope_roles", f.Roles...),
				qdrant.NewIsEmpty("scope_roles"),
			},
		})
	}
	must = append(must, roleCond)

	out := &qdrant.Filter{Must: must}
	if len(f.Exclude) > 0 {
		ids := make([]*qdrant.PointId, len(f.Exclude))
		for i, id := range f.Exclude {
			ids[i] = qdrant.NewID(id)
		}
		out.MustNot = []*qdrant.Condition{qdrant.NewHasID(ids...)}
	}
	return out
}

// payloadMap converts a Payload to a Qdrant payload. Empty string fields are
// omitted so an IsEmpty filter matches a public scope, and scope_roles is a
// list because a scope may grant more than one role.
func payloadMap(p Payload) (map[string]*qdrant.Value, error) {
	m := map[string]any{
		"chunk_id":    p.ChunkID,
		"document_id": p.DocumentID,
	}
	for field, value := range map[string]string{
		"scope_id": p.ScopeID, "source": p.Source, "type": p.Type,
		"language": p.Language, "repository": p.Repository,
	} {
		if value != "" {
			m[field] = value
		}
	}
	if len(p.ScopeRoles) > 0 {
		roles := make([]any, len(p.ScopeRoles))
		for i, r := range p.ScopeRoles {
			roles[i] = r
		}
		m["scope_roles"] = roles
	}
	return qdrant.TryValueMap(m)
}

// payloadString reads a string field from a returned payload.
func payloadString(payload map[string]*qdrant.Value, key string) string {
	v, ok := payload[key]
	if !ok {
		return ""
	}
	return v.GetStringValue()
}

// pointIDString renders a returned PointId as the UUID string used to build it.
func pointIDString(id *qdrant.PointId) string {
	if id == nil {
		return ""
	}
	if s := id.GetUuid(); s != "" {
		return s
	}
	return fmt.Sprintf("%d", id.GetNum())
}
