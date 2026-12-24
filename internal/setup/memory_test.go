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

// TestRecordMemoryAndLoad checks the record round-trips the observed environment
// and stores only the share-safe subset (the folder name, never a path).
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
	env := mem.Environment
	if env.CtxforgeVersion != "1.2.3" || env.Purpose != "library-or-service" {
		t.Fatalf("unexpected environment: %+v", env)
	}
	if len(env.Languages) != 1 || env.Languages[0].Name != "Go" || env.Languages[0].Count != 3 {
		t.Fatalf("languages not carried: %+v", env.Languages)
	}
	if env.Files != 3 || env.Bytes != 120 {
		t.Fatalf("totals not carried: %+v", env)
	}
	if mem.Created == "" || mem.Updated == "" {
		t.Fatalf("timestamps missing: %+v", mem)
	}
}

// TestRecordMemoryReplacesEnvironment proves a second pass replaces the single
// environment block instead of appending history, and keeps the first creation
// time.
func TestRecordMemoryReplacesEnvironment(t *testing.T) {
	root := t.TempDir()
	if _, err := ensureStateDir(root); err != nil {
		t.Fatal(err)
	}
	f := sampleFacts()
	if _, err := RecordMemory(root, "1.2.3", &f); err != nil {
		t.Fatalf("record: %v", err)
	}
	first, _ := LoadMemory(root)

	changed := f
	changed.Totals.Files = 9
	if _, err := RecordMemory(root, "1.2.3", &changed); err != nil {
		t.Fatalf("record changed: %v", err)
	}
	second, _ := LoadMemory(root)
	if second.Environment.Files != 9 {
		t.Fatalf("environment not replaced: files = %d, want 9", second.Environment.Files)
	}
	if second.Created != first.Created {
		t.Fatalf("created should be stable: %q -> %q", first.Created, second.Created)
	}
}
