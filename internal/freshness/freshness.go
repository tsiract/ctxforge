// Package freshness compares inventory snapshots without interpreting source code.
package freshness

import (
	"fmt"
	"sort"

	"github.com/tsiract/ctxforge/internal/repository"
)

type Change struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
}
type Result struct {
	SchemaVersion int      `json:"schema_version"`
	Fresh         bool     `json:"fresh"`
	Changes       []Change `json:"changes"`
	Limitations   []string `json:"limitations"`
}

func Compare(old, current repository.Inventory) (Result, error) {
	if old.SchemaVersion != 1 || old.Classification != "observed" || old.Files == nil {
		return Result{}, fmt.Errorf("unsupported or invalid inventory")
	}
	index := func(inv repository.Inventory) (map[string]repository.File, error) {
		m := make(map[string]repository.File, len(inv.Files))
		for _, f := range inv.Files {
			if f.Path == "" {
				return nil, fmt.Errorf("invalid inventory entry")
			}
			if _, ok := m[f.Path]; ok {
				return nil, fmt.Errorf("duplicate inventory path")
			}
			m[f.Path] = f
		}
		return m, nil
	}
	a, err := index(old)
	if err != nil {
		return Result{}, err
	}
	b, err := index(current)
	if err != nil {
		return Result{}, err
	}
	r := Result{SchemaVersion: 1, Fresh: true, Changes: []Change{}, Limitations: []string{"Compares file inventory entries only, not Git state, directories, symlink targets, or other context artifacts.", "Renames are reported as a deletion and an addition."}}
	for p, f := range a {
		n, ok := b[p]
		if !ok {
			r.Changes = append(r.Changes, Change{p, "deleted"})
		} else if f != n {
			r.Changes = append(r.Changes, Change{p, "modified"})
		}
	}
	for p := range b {
		if _, ok := a[p]; !ok {
			r.Changes = append(r.Changes, Change{p, "added"})
		}
	}
	sort.Slice(r.Changes, func(i, j int) bool { return r.Changes[i].Path < r.Changes[j].Path })
	r.Fresh = len(r.Changes) == 0
	return r, nil
}
