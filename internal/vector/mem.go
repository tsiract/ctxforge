package vector

import (
	"context"
	"math"
	"sort"
	"sync"
)

// Mem is an in-memory vector.Store. It is not a fake: it implements the same
// contract as the Qdrant adapter (deterministic ids, upsert-in-place, filtering,
// deletion) so tests exercise the real pipeline without a server, and a caller
// can use it as a process-local store. It is brute force, so it is meant for
// tests and small data, not for large collections.
type Mem struct {
	mu         sync.Mutex
	coll       Collection
	points     map[string]Point
	ready      bool
	failHealth error
}

// NewMem returns an empty in-memory store.
func NewMem() *Mem {
	return &Mem{points: map[string]Point{}}
}

// Ensure records the collection shape. A dimension change is rejected, matching
// the Qdrant adapter's guard against mixing incompatible vectors.
func (m *Mem) Ensure(_ context.Context, c Collection) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c.Name == "" {
		return ErrNotReady
	}
	if m.ready && m.coll.Dim != 0 && c.Dim != m.coll.Dim {
		return ErrNotReady
	}
	m.coll = c
	m.ready = true
	return nil
}

// Health reports reachability. Set failHealth to simulate an outage in a test.
func (m *Mem) Health(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failHealth != nil {
		return m.failHealth
	}
	return nil
}

// SetHealthError makes Health (and operations that consult it) fail, so a test
// can drive the unavailable path.
func (m *Mem) SetHealthError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failHealth = err
}

// Upsert writes points by id, replacing any existing point with the same id.
func (m *Mem) Upsert(_ context.Context, points []Point) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ready {
		return ErrNotReady
	}
	for _, p := range points {
		if len(p.Vector) != m.coll.Dim {
			return ErrNotReady
		}
		cp := p
		cp.Vector = append([]float32(nil), p.Vector...)
		m.points[p.ID] = cp
	}
	return nil
}

// Search returns the nearest points honoring the filter, ranked by the
// collection's distance metric.
func (m *Mem) Search(_ context.Context, q Query) ([]Scored, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ready {
		return nil, ErrNotReady
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 10
	}
	excluded := map[string]bool{}
	for _, id := range q.Filter.Exclude {
		excluded[id] = true
	}
	out := make([]Scored, 0, len(m.points))
	for id, p := range m.points {
		if excluded[id] {
			continue
		}
		if !matchFilter(p.Payload, q.Filter) {
			continue
		}
		out = append(out, Scored{ID: id, ChunkID: p.Payload.ChunkID, Score: score(m.coll.Distance, q.Vector, p.Vector)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// Delete removes points by id.
func (m *Mem) Delete(_ context.Context, ids []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ready {
		return ErrNotReady
	}
	for _, id := range ids {
		delete(m.points, id)
	}
	return nil
}

// DeleteByDocument removes every point of a document.
func (m *Mem) DeleteByDocument(_ context.Context, documentID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ready {
		return ErrNotReady
	}
	for id, p := range m.points {
		if p.Payload.DocumentID == documentID {
			delete(m.points, id)
		}
	}
	return nil
}

// Count reports how many points are stored.
func (m *Mem) Count(context.Context) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.points), nil
}

// Close releases nothing; it exists to satisfy the interface.
func (m *Mem) Close() error { return nil }

// matchFilter applies the same rules as the Qdrant filter: every non-empty
// field must match, and roles follow the public-or-shared rule.
func matchFilter(p Payload, f Filter) bool {
	if f.ScopeID != "" && p.ScopeID != f.ScopeID {
		return false
	}
	if f.Source != "" && p.Source != f.Source {
		return false
	}
	if f.Type != "" && p.Type != f.Type {
		return false
	}
	if f.Language != "" && p.Language != f.Language {
		return false
	}
	if f.Repository != "" && p.Repository != f.Repository {
		return false
	}
	// Roles: an empty caller role list matches only public points; a non-empty
	// list matches a public point or one sharing a role. This mirrors
	// store.Authorized, which remains the authoritative check.
	if len(f.Roles) == 0 {
		if len(p.ScopeRoles) > 0 {
			return false
		}
	} else if len(p.ScopeRoles) > 0 {
		shared := false
		for _, r := range f.Roles {
			for _, s := range p.ScopeRoles {
				if r == s {
					shared = true
				}
			}
		}
		if !shared {
			return false
		}
	}
	return true
}

func score(dist Distance, a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	switch dist {
	case Euclid:
		var sum float64
		for i := range a {
			d := float64(a[i]) - float64(b[i])
			sum += d * d
		}
		// Return the negative distance so larger is still better, matching how
		// callers rank (best first).
		return -math.Sqrt(sum)
	case Dot:
		var dot float64
		for i := range a {
			dot += float64(a[i]) * float64(b[i])
		}
		return dot
	default:
		var dot, na, nb float64
		for i := range a {
			x, y := float64(a[i]), float64(b[i])
			dot += x * y
			na += x * x
			nb += y * y
		}
		if na == 0 || nb == 0 {
			return 0
		}
		return dot / (math.Sqrt(na) * math.Sqrt(nb))
	}
}
