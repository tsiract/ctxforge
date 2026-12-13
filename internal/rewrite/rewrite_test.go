package rewrite

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tsiract/ctxforge/internal/extract"
)

func goBackend() extract.Facts {
	return extract.Facts{Languages: []extract.Count{{Name: "Go", Count: 12}}}
}

func offerIDs(s Suggestion) map[string]bool {
	set := map[string]bool{}
	for _, o := range s.Offers {
		set[o.Target.ID] = true
	}
	return set
}

func blockedIDs(s Suggestion) map[string]bool {
	set := map[string]bool{}
	for _, b := range s.Blocked {
		set[b.Target.ID] = true
	}
	return set
}

// A target at or below the detected tier must never be offered: that is the
// no-downgrade rule. Go (backend tier 2) cannot offer Go, but may offer Rust.
func TestSuggestNeverDowngrades(t *testing.T) {
	s := Suggest(goBackend())
	offers := offerIDs(s)
	blocked := blockedIDs(s)

	if !offers["rust"] {
		t.Fatalf("Rust should be offered as an upgrade over Go; offers=%v", offers)
	}
	if offers["go"] {
		t.Fatalf("Go must not be offered to a Go project (downgrade); offers=%v", offers)
	}
	if !blocked["go"] {
		t.Fatalf("Go should be reported as blocked, not hidden; blocked=%v", blocked)
	}
	// An absent area is offered as an addition, not an upgrade.
	if !offers["svelte-vite"] {
		t.Fatalf("an absent frontend should offer Svelte; offers=%v", offers)
	}
	for _, o := range s.Offers {
		if o.Target.ID == "svelte-vite" && o.Upgrade {
			t.Fatalf("an absent-area offer must not be marked as an upgrade")
		}
	}
}

func TestAddCardRefusesNonOfferedTarget(t *testing.T) {
	root := t.TempDir()
	if _, err := AddCard(root, goBackend(), ColumnProposed, "go", ""); err == nil {
		t.Fatalf("adding a downgrade target must fail")
	}
	if _, err := AddCard(root, goBackend(), ColumnProposed, "does-not-exist", ""); err == nil {
		t.Fatalf("adding an unknown target must fail")
	}
}

func TestBoardLifecycle(t *testing.T) {
	root := t.TempDir()
	b, err := AddCard(root, goBackend(), ColumnProposed, "rust", "")
	if err != nil {
		t.Fatalf("add rust: %v", err)
	}
	if findCard(b, "rust") != ColumnProposed {
		t.Fatalf("rust should be in %s, got %s", ColumnProposed, findCard(b, "rust"))
	}
	// The board is a project file so the CLI and the UI share one source of truth.
	if _, err := os.Stat(filepath.Join(Dir(root), boardFile)); err != nil {
		t.Fatalf("board file not written: %v", err)
	}
	if _, err := AddCard(root, goBackend(), ColumnProposed, "rust", ""); err == nil {
		t.Fatalf("a target may appear on the board at most once")
	}
	if _, err := MoveCard(root, "rust", ColumnDoing); err != nil {
		t.Fatalf("move rust: %v", err)
	}
	reloaded, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if findCard(reloaded, "rust") != ColumnDoing {
		t.Fatalf("rust should have moved to %s, got %s", ColumnDoing, findCard(reloaded, "rust"))
	}
	if plan := Plan(reloaded); len(plan) != 1 || plan[0].Target.ID != "rust" || len(plan[0].Steps) == 0 {
		t.Fatalf("plan should carry the rust migration and its parts, got %+v", plan)
	}
	if _, err := RemoveCard(root, "rust"); err != nil {
		t.Fatalf("remove rust: %v", err)
	}
	if _, err := Load(root); err != nil {
		t.Fatalf("load after remove: %v", err)
	}
	if _, err := MoveCard(root, "rust", ColumnDone); err == nil {
		t.Fatalf("moving a removed card must fail")
	}
}

func TestLoadMissingDirectoryGivesEmptyBoard(t *testing.T) {
	b, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(b.Columns) != len(defaultColumns) {
		t.Fatalf("an empty board should have the default columns, got %d", len(b.Columns))
	}
}
