package setup

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/tsiract/ctxforge/internal/extract"
)

func sampleFacts() extract.Facts {
	return extract.Facts{
		SchemaVersion: 1,
		Platforms: []extract.Platform{
			{ID: "go-project", Name: "Go project", Kind: "library-or-service"},
		},
		Languages:  []extract.Count{{Name: "Go", Count: 3}},
		Manifests:  []extract.Manifest{{Path: "go.mod", Kind: "go.mod"}},
		Workspaces: []extract.Workspace{},
		Routes:     []extract.Route{},
		Tables:     []extract.Table{},
		Purpose:    extract.Purpose{Kind: "library-or-service", Confidence: "medium"},
		Totals:     extract.Totals{Files: 3, Bytes: 120},
	}
}

// TestRecordMemoryRequiresStateDir proves a bare analysis never creates the
// project state directory on its own.
func TestRecordMemoryRequiresStateDir(t *testing.T) {
	root := t.TempDir()
	if _, err := RecordMemory(root, "v", nil); !errors.Is(err, ErrNoProjectState) {
		t.Fatalf("expected ErrNoProjectState, got %v", err)
	}
	if _, err := LoadMemory(root); err == nil {
		t.Fatal("memory file should not exist for an uninitialized project")
	}
}

// TestRecordMemoryAndLoad checks the record round-trips the observed facts and
// stores only the share-safe subset (the folder name, never a path).
func TestRecordMemoryAndLoad(t *testing.T) {
	root := t.TempDir()
	if _, err := ensureStateDir(root); err != nil {
		t.Fatal(err)
	}
	f := sampleFacts()
	if _, err := RecordMemory(root, "1.2.3", &f); err != nil {
		t.Fatalf("record: %v", err)
	}
	mem, err := LoadMemory(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if mem.Schema != memorySchema {
		t.Fatalf("schema = %d, want %d", mem.Schema, memorySchema)
	}
	if mem.Project != filepath.Base(root) {
		t.Fatalf("project = %q, want %q", mem.Project, filepath.Base(root))
	}
	if len(mem.Observations) != 1 {
		t.Fatalf("observations = %d, want 1", len(mem.Observations))
	}
	snap := mem.Observations[0]
	if snap.CtxforgeVersion != "1.2.3" || snap.Purpose != "library-or-service" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
	if len(snap.Languages) != 1 || snap.Languages[0].Name != "Go" || snap.Languages[0].Count != 3 {
		t.Fatalf("languages not carried: %+v", snap.Languages)
	}
	if snap.Files != 3 || snap.Bytes != 120 {
		t.Fatalf("totals not carried: %+v", snap)
	}
	if mem.Created == "" || mem.Updated == "" {
		t.Fatalf("timestamps missing: %+v", mem)
	}
}

// TestRecordMemoryDedupesUnchanged re-recording the same observation bumps the
// time without adding a duplicate history line.
func TestRecordMemoryDedupesUnchanged(t *testing.T) {
	root := t.TempDir()
	if _, err := ensureStateDir(root); err != nil {
		t.Fatal(err)
	}
	f := sampleFacts()
	for i := 0; i < 3; i++ {
		if _, err := RecordMemory(root, "1.2.3", &f); err != nil {
			t.Fatalf("record %d: %v", i, err)
		}
	}
	mem, _ := LoadMemory(root)
	if len(mem.Observations) != 1 {
		t.Fatalf("unchanged observations = %d, want 1", len(mem.Observations))
	}
	// A real change adds a line.
	changed := f
	changed.Totals.Files = 4
	if _, err := RecordMemory(root, "1.2.3", &changed); err != nil {
		t.Fatalf("record changed: %v", err)
	}
	mem, _ = LoadMemory(root)
	if len(mem.Observations) != 2 {
		t.Fatalf("after change observations = %d, want 2", len(mem.Observations))
	}
}

// TestRecordMemoryCapsHistory proves the history is bounded and keeps the most
// recent observations.
func TestRecordMemoryCapsHistory(t *testing.T) {
	root := t.TempDir()
	if _, err := ensureStateDir(root); err != nil {
		t.Fatal(err)
	}
	existing := Memory{Schema: memorySchema, Project: filepath.Base(root)}
	for i := 0; i < maxObservations; i++ {
		existing.Observations = append(existing.Observations, Snapshot{Files: i})
	}
	if err := writeMemory(root, existing); err != nil {
		t.Fatal(err)
	}
	f := sampleFacts()
	f.Totals.Files = 100000
	if _, err := RecordMemory(root, "v", &f); err != nil {
		t.Fatalf("record: %v", err)
	}
	mem, _ := LoadMemory(root)
	if len(mem.Observations) != maxObservations {
		t.Fatalf("observations = %d, want %d", len(mem.Observations), maxObservations)
	}
	if got := mem.Observations[0].Files; got != 1 {
		t.Fatalf("oldest kept = %d, want 1 (index 0 dropped)", got)
	}
	if got := mem.Observations[len(mem.Observations)-1].Files; got != 100000 {
		t.Fatalf("newest = %d, want 100000", got)
	}
}
