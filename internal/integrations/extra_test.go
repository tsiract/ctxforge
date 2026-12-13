package integrations

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindUnknownName(t *testing.T) {
	if _, ok := Find("does-not-exist"); ok {
		t.Fatal("expected Find to report a miss")
	}
}

func TestNamesSelectionVariants(t *testing.T) {
	all, err := names([]string{"all"})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != len(specs) {
		t.Fatalf("all = %d, want %d", len(all), len(specs))
	}
	// Empty parts and duplicates are skipped, and the result is trimmed/sorted.
	chosen, err := names([]string{"extract, ,search,search"})
	if err != nil {
		t.Fatal(err)
	}
	if len(chosen) != 2 || chosen[0].name != "extract" || chosen[1].name != "search" {
		t.Fatalf("unexpected selection: %+v", chosen)
	}
}

func TestPlanReportsExistingStates(t *testing.T) {
	root := t.TempDir()
	if _, err := Install(root, nil); err != nil {
		t.Fatal(err)
	}
	// Make one file differ so Plan reports it as left unchanged.
	changed := filepath.Join(Dir(root), "search.workflow.json")
	if err := os.WriteFile(changed, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	results, err := Plan(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	var identical, changedSeen bool
	for _, r := range results {
		switch r.Path {
		case changed:
			if r.Status != "exists (left unchanged)" {
				t.Fatalf("changed file status = %q", r.Status)
			}
			changedSeen = true
		default:
			if r.Status != "already present (identical)" {
				t.Fatalf("%s status = %q", r.Name, r.Status)
			}
			identical = true
		}
	}
	if !identical || !changedSeen {
		t.Fatalf("missing states: identical=%v changed=%v", identical, changedSeen)
	}
	if _, err := Plan(root, []string{"nope"}); err == nil {
		t.Fatal("expected error for unknown template in Plan")
	}
}

func TestInstallFailsWhenDestinationBlocked(t *testing.T) {
	root := t.TempDir()
	// A regular file where the integrations tree should be makes MkdirAll fail.
	blocker := filepath.Join(root, ".ai-context", "integrations")
	if err := os.MkdirAll(filepath.Dir(blocker), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(root, nil); err == nil {
		t.Fatal("expected Install to fail when the destination cannot be created")
	}
}

func TestWriteNewReportsMissingParent(t *testing.T) {
	dir := t.TempDir()
	if _, err := writeNew(filepath.Join(dir, "missing", "out.json"), []byte("x")); err == nil {
		t.Fatal("expected an error when the parent directory is absent")
	}
}
