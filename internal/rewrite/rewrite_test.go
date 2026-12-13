package rewrite

import (
	"os"
	"path/filepath"
	"strings"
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

// A hand-off queues the card for an AI, moves it to "doing" and scaffolds a
// brand-new output folder. It must never write into the source project.
func TestHandoffScaffoldsNewFolder(t *testing.T) {
	root := t.TempDir()
	sentinel := filepath.Join(root, "app.go")
	if err := os.WriteFile(sentinel, []byte("package main\n"), 0o600); err != nil {
		t.Fatalf("seed source: %v", err)
	}
	if _, err := AddCard(root, goBackend(), ColumnPlanned, "rust", ""); err != nil {
		t.Fatalf("add rust: %v", err)
	}
	board, sc, err := Handoff(root, goBackend(), "rust", "claude")
	if err != nil {
		t.Fatalf("handoff: %v", err)
	}
	if findCard(board, "rust") != ColumnDoing {
		t.Fatalf("a handed-off card should move to %s, got %s", ColumnDoing, findCard(board, "rust"))
	}
	card, _ := cardByTarget(board, "rust")
	if card.Agent != "claude" || card.State != StateQueued {
		t.Fatalf("card should be queued for claude, got agent=%q state=%q", card.Agent, card.State)
	}
	for _, name := range []string{briefFile, manifestFile} {
		if _, err := os.Stat(filepath.Join(sc.Dir, name)); err != nil {
			t.Fatalf("scaffold missing %s: %v", name, err)
		}
	}
	// The recreated project is a new folder; the source is untouched.
	if sc.Dir == root || !strings.HasPrefix(sc.Rel, filepath.Join(".ai-context", DirName, outDirName)) {
		t.Fatalf("output must be a fresh folder, got %q", sc.Rel)
	}
	if _, err := os.Stat(filepath.Join(sc.Dir, "app.go")); err == nil {
		t.Fatalf("the scaffold must not copy source files")
	}
	if _, _, err := Handoff(root, goBackend(), "rust", "codex"); err == nil {
		t.Fatalf("a card may be handed off only once")
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("the source project must be left intact: %v", err)
	}
}

func TestSetStateRequiresHandoff(t *testing.T) {
	root := t.TempDir()
	if _, err := AddCard(root, goBackend(), ColumnProposed, "rust", ""); err != nil {
		t.Fatalf("add rust: %v", err)
	}
	if _, err := SetState(root, "rust", StateRunning); err == nil {
		t.Fatalf("setting state before a hand-off must fail")
	}
	if _, _, err := Handoff(root, goBackend(), "rust", "claude"); err != nil {
		t.Fatalf("handoff: %v", err)
	}
	b, err := SetState(root, "rust", StateRunning)
	if err != nil {
		t.Fatalf("set state: %v", err)
	}
	if card, _ := cardByTarget(b, "rust"); card.State != StateRunning {
		t.Fatalf("state should be %s, got %s", StateRunning, card.State)
	}
	if _, err := SetState(root, "rust", "bogus"); err == nil {
		t.Fatalf("an unknown state must fail")
	}
}

func TestHandoffRefusesDowngrade(t *testing.T) {
	root := t.TempDir()
	if _, err := AddCard(root, goBackend(), ColumnProposed, "rust", ""); err != nil {
		t.Fatalf("add rust: %v", err)
	}
	// Go is blocked for a Go project, so it can never be handed off.
	if _, _, err := Handoff(root, goBackend(), "go", "claude"); err == nil {
		t.Fatalf("handing off a downgrade must fail")
	}
}
