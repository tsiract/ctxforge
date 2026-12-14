package rewrite

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/extract"
)

func goBackend() extract.Facts {
	return extract.Facts{Languages: []extract.Count{{Name: "Go", Count: 12}}}
}

// A Node.js backend that happens to contain a stray Python file must still be
// reported as a Node.js server: the concrete backend signal wins over the bare
// language name, so the detected stack is not masked by one unrelated file.
func TestDetectedStackPrefersSpecificSignal(t *testing.T) {
	facts := extract.Facts{
		Languages: []extract.Count{
			{Name: "JavaScript", Count: 40},
			{Name: "TypeScript", Count: 6},
			{Name: "Python", Count: 1},
		},
		Platforms: []extract.Platform{{ID: "nodejs-backend", Name: "Node.js backend", Kind: "backend"}},
	}
	s := Suggest(facts)
	var backend *Source
	for i := range s.Source {
		if s.Source[i].Area == "backend" {
			backend = &s.Source[i]
		}
	}
	if backend == nil {
		t.Fatalf("a backend stack should be detected; source=%v", s.Source)
	}
	if backend.Stack != "Node.js server" {
		t.Fatalf("expected the Node.js backend signal to name the stack; got %q", backend.Stack)
	}
}

// A project that is genuinely only Python still reports Python as its backend.
func TestDetectedStackFallsBackToLanguage(t *testing.T) {
	facts := extract.Facts{Languages: []extract.Count{{Name: "Python", Count: 20}}}
	s := Suggest(facts)
	var backend *Source
	for i := range s.Source {
		if s.Source[i].Area == "backend" {
			backend = &s.Source[i]
		}
	}
	if backend == nil || backend.Stack != "Python" {
		t.Fatalf("a pure Python project should report Python; got %+v", backend)
	}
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

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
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

// The recommendation leads with the single best-fit upgrade for a detected
// area, derived from the analysis, instead of dumping every target.
func TestRecommendPicksBestUpgrade(t *testing.T) {
	s := Suggest(goBackend())
	rec := s.Recommendation
	if rec.Verdict != "rewrite" {
		t.Fatalf("a Go project has a genuine upgrade; verdict=%q", rec.Verdict)
	}
	if rec.Target == nil || rec.Target.ID != "rust" {
		t.Fatalf("the best upgrade over Go is Rust; target=%+v", rec.Target)
	}
	if rec.Area != "backend" || rec.From != "Go" {
		t.Fatalf("the recommendation must cite the detected stack; area=%q from=%q", rec.Area, rec.From)
	}
	for _, a := range rec.Alternatives {
		if a.Target.ID == "rust" {
			t.Fatalf("the chosen target must not also appear as an alternative")
		}
	}
}

// A project already on the most optimized stack is told to improve in place,
// never to rewrite.
func TestRecommendImprovesWhenAlreadyOptimal(t *testing.T) {
	s := Suggest(extract.Facts{Languages: []extract.Count{{Name: "Svelte", Count: 9}}})
	rec := s.Recommendation
	if rec.Verdict != "improvement" {
		t.Fatalf("a Svelte front end is already top tier; verdict=%q", rec.Verdict)
	}
	if rec.Target != nil {
		t.Fatalf("an improvement verdict must not name a rewrite target; target=%+v", rec.Target)
	}
	if len(rec.Improvements) == 0 {
		t.Fatalf("an improvement verdict must list at least one improvement")
	}
}

// With no recognizable stack the brain declines rather than guessing.
func TestRecommendUnknownWithoutSignal(t *testing.T) {
	rec := Suggest(extract.Facts{}).Recommendation
	if rec.Verdict != "unknown" {
		t.Fatalf("an empty project has nothing to recommend; verdict=%q", rec.Verdict)
	}
	if rec.Target != nil {
		t.Fatalf("an unknown verdict must not name a target; target=%+v", rec.Target)
	}
}

// A curated target ctxforge does not offer can never be placed: a downgrade is
// refused in the package, so the CLI and the UI cannot add one either.
func TestAddCardRefusesNonOfferedTarget(t *testing.T) {
	root := t.TempDir()
	if _, err := AddCard(root, goBackend(), "go", ""); err == nil {
		t.Fatalf("adding a downgrade target must fail")
	}
	if _, err := AddCard(root, goBackend(), "does-not-exist", ""); err == nil {
		t.Fatalf("adding an unknown target must fail")
	}
}

// A curated card starts in Evaluate and the user may move it only to Todo. The
// rest of the lifecycle belongs to the AI, and the board is one project file the
// CLI and the UI share.
func TestBoardLifecycle(t *testing.T) {
	root := t.TempDir()
	b, err := AddCard(root, goBackend(), "rust", "")
	if err != nil {
		t.Fatalf("add rust: %v", err)
	}
	if findCard(b, "rust") != ColumnEvaluate {
		t.Fatalf("rust should start in %s, got %s", ColumnEvaluate, findCard(b, "rust"))
	}
	if _, err := os.Stat(filepath.Join(Dir(root), boardFile)); err != nil {
		t.Fatalf("board file not written: %v", err)
	}
	if _, err := AddCard(root, goBackend(), "rust", ""); err == nil {
		t.Fatalf("a target may appear on the board at most once")
	}
	// The user moves a ticket only Evaluate -> Todo; every other move is refused.
	if _, err := MoveCard(root, "rust", ColumnDoing); err == nil {
		t.Fatalf("a user must not move a ticket past Todo")
	}
	if _, err := MoveCard(root, "rust", ColumnDone); err == nil {
		t.Fatalf("a user must not move a ticket straight to Done")
	}
	if _, err := MoveCard(root, "rust", ColumnTodo); err != nil {
		t.Fatalf("move rust to todo: %v", err)
	}
	reloaded, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if findCard(reloaded, "rust") != ColumnTodo {
		t.Fatalf("rust should have moved to %s, got %s", ColumnTodo, findCard(reloaded, "rust"))
	}
	if plan := Plan(reloaded); len(plan) != 1 || plan[0].Target.ID != "rust" || len(plan[0].Steps) == 0 {
		t.Fatalf("plan should carry the rust migration and its parts, got %+v", plan)
	}
	if _, err := RemoveCard(root, "rust"); err != nil {
		t.Fatalf("remove rust: %v", err)
	}
	if _, err := MoveCard(root, "rust", ColumnTodo); err == nil {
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

// A user ticket is authored freely, in any area, and starts in Evaluate with a
// stable slug id; a second ticket with the same title gets a suffix.
func TestAddTicket(t *testing.T) {
	root := t.TempDir()
	b, id, err := AddTicket(root, "Add export button", "frontend", "for the report page")
	if err != nil {
		t.Fatalf("add ticket: %v", err)
	}
	if id != "ticket-add-export-button" {
		t.Fatalf("ticket id = %q, want ticket-add-export-button", id)
	}
	card, ok := cardByID(b, id)
	if !ok || !card.Custom {
		t.Fatalf("ticket should be a custom card, got %+v", card)
	}
	if card.Area != "frontend" || card.Note != "for the report page" {
		t.Fatalf("ticket should keep area and note, got %+v", card)
	}
	if findCard(b, id) != ColumnEvaluate {
		t.Fatalf("a ticket should start in %s, got %s", ColumnEvaluate, findCard(b, id))
	}
	if _, id2, err := AddTicket(root, "Add export button", "frontend", ""); err != nil || id2 == id {
		t.Fatalf("a duplicate title needs a unique id, got %q (%v)", id2, err)
	}
	if _, _, err := AddTicket(root, "   ", "", ""); err == nil {
		t.Fatalf("a ticket needs a title")
	}
}

// The scheduler picks a Todo ticket up: it moves to In Progress, records where
// the project is recreated and scaffolds a brand-new output folder. It must
// never write into the source project.
func TestPickUpScaffoldsNewFolder(t *testing.T) {
	root := t.TempDir()
	sentinel := filepath.Join(root, "app.go")
	if err := os.WriteFile(sentinel, []byte("package main\n"), 0o600); err != nil {
		t.Fatalf("seed source: %v", err)
	}
	if _, err := AddCard(root, goBackend(), "rust", ""); err != nil {
		t.Fatalf("add rust: %v", err)
	}
	if _, err := MoveCard(root, "rust", ColumnTodo); err != nil {
		t.Fatalf("move to todo: %v", err)
	}
	board, sc, err := PickUp(root, goBackend(), "rust", "claude")
	if err != nil {
		t.Fatalf("pick up: %v", err)
	}
	if findCard(board, "rust") != ColumnDoing {
		t.Fatalf("a picked-up card should move to %s, got %s", ColumnDoing, findCard(board, "rust"))
	}
	card, _ := cardByID(board, "rust")
	if card.Agent != "claude" || card.State != StageQueued || card.OutDir != sc.Rel {
		t.Fatalf("card should be queued for claude with its output, got %+v", card)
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
	if _, _, err := PickUp(root, goBackend(), "rust", "codex"); err == nil {
		t.Fatalf("a card is picked up only from Todo")
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("the source project must be left intact: %v", err)
	}
}

// PickUp requires the ticket to be in Todo; an absent ticket and a card still in
// Evaluate are both refused.
func TestPickUpRequiresTodo(t *testing.T) {
	root := t.TempDir()
	if _, err := AddCard(root, goBackend(), "rust", ""); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, _, err := PickUp(root, goBackend(), "rust", "claude"); err == nil {
		t.Fatalf("a card not in Todo must not be picked up")
	}
	if _, _, err := PickUp(t.TempDir(), goBackend(), "ghost", "claude"); err == nil {
		t.Fatalf("an absent card must not be picked up")
	}
}

// Finish moves an In Progress ticket to Done; reopening it moves it back to In
// Progress and requires a reason, with optional images.
func TestFinishAndReopen(t *testing.T) {
	root := t.TempDir()
	if _, err := AddCard(root, goBackend(), "rust", ""); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := MoveCard(root, "rust", ColumnTodo); err != nil {
		t.Fatalf("move: %v", err)
	}
	if _, _, err := PickUp(root, goBackend(), "rust", "claude"); err != nil {
		t.Fatalf("pick up: %v", err)
	}
	if _, err := Finish(root, "rust"); err != nil {
		t.Fatalf("finish: %v", err)
	}
	b, _ := Load(root)
	if findCard(b, "rust") != ColumnDone {
		t.Fatalf("finish should land the card in %s, got %s", ColumnDone, findCard(b, "rust"))
	}
	// A reopen without a comment is refused: the user must say what went wrong.
	if _, err := ReopenCard(root, "rust", "   ", nil); err == nil {
		t.Fatalf("a reopen without a comment must fail")
	}
	b, err := ReopenCard(root, "rust", "the layout is wrong", []Attachment{{Name: "bug.png", Data: []byte("png")}})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if findCard(b, "rust") != ColumnDoing {
		t.Fatalf("a reopened card should be In Progress, got %s", findCard(b, "rust"))
	}
	card, _ := cardByID(b, "rust")
	if card.State != StageQueued {
		t.Fatalf("a reopened card should be re-queued, got state=%q", card.State)
	}
	if len(card.Comments) != 1 || card.Comments[0].Text != "the layout is wrong" {
		t.Fatalf("the reopen comment should be recorded, got %+v", card.Comments)
	}
	if len(card.Comments[0].Images) != 1 {
		t.Fatalf("the reopen image should be recorded, got %+v", card.Comments[0].Images)
	}
	if _, err := os.Stat(filepath.Join(Dir(root), card.Comments[0].Images[0])); err != nil {
		t.Fatalf("the attached image should be written: %v", err)
	}
	// Only a Done ticket can be reopened.
	if _, err := ReopenCard(root, "rust", "again", nil); err == nil {
		t.Fatalf("reopening a card that is not Done must fail")
	}
}

// The pipeline is deterministic: analysis, implement and verification always
// run; e2e — and its screenshots — only for a front-end ticket.
func TestStagesDeterministic(t *testing.T) {
	backend := Card{ID: "ticket-b", Title: "b", Area: "backend"}
	if IsFrontend(backend) {
		t.Fatalf("a backend ticket must not be front end")
	}
	if want := []string{StageAnalysis, StageImplement, StageVerification, StageDone}; !equalStrings(Stages(backend), want) {
		t.Fatalf("backend stages = %v, want %v", Stages(backend), want)
	}
	frontend := Card{ID: "ticket-f", Title: "f", Area: "frontend"}
	if !IsFrontend(frontend) {
		t.Fatalf("a frontend ticket must be front end")
	}
	if want := []string{StageAnalysis, StageImplement, StageVerification, StageE2E, StageDone}; !equalStrings(Stages(frontend), want) {
		t.Fatalf("frontend stages = %v, want %v", Stages(frontend), want)
	}
	// A card with no area of its own inherits its curated target's area.
	if !IsFrontend(Card{ID: "svelte-vite", Target: "svelte-vite"}) {
		t.Fatalf("a curated frontend target must be front end")
	}
}

// RunTicket drives a front-end ticket all the way to Done and records the
// deterministic e2e coverage the screenshots must show.
func TestRunTicketFrontendWritesE2ECoverage(t *testing.T) {
	root := t.TempDir()
	_, id, err := AddTicket(root, "Landing page redesign", "frontend", "")
	if err != nil {
		t.Fatalf("add ticket: %v", err)
	}
	if _, err := MoveCard(root, id, ColumnTodo); err != nil {
		t.Fatalf("move: %v", err)
	}
	res, err := RunTicket(root, allOffered(), id, "claude")
	if err != nil {
		t.Fatalf("run ticket: %v", err)
	}
	if !res.E2E || len(res.Screenshots) == 0 {
		t.Fatalf("a front-end ticket must run e2e with screenshots, got %+v", res)
	}
	if want := []string{StageAnalysis, StageImplement, StageVerification, StageE2E, StageDone}; !equalStrings(res.Stages, want) {
		t.Fatalf("stages = %v, want %v", res.Stages, want)
	}
	b, _ := Load(root)
	if findCard(b, id) != ColumnDone {
		t.Fatalf("a run ticket should end in %s, got %s", ColumnDone, findCard(b, id))
	}
	// The coverage record is deterministic and written into the output folder.
	raw, err := os.ReadFile(filepath.Join(root, res.OutDir, e2eDirName, coverageFile))
	if err != nil {
		t.Fatalf("read coverage: %v", err)
	}
	var cov e2eCoverage
	if err := json.Unmarshal(raw, &cov); err != nil {
		t.Fatalf("decode coverage: %v", err)
	}
	if !cov.Frontend || cov.Ticket != id || !equalStrings(cov.Targets, res.Screenshots) {
		t.Fatalf("coverage should match the run, got %+v", cov)
	}
}

// A backend ticket runs the same pipeline without the e2e stage, and therefore
// writes no coverage and captures no screenshot.
func TestRunTicketBackendSkipsE2E(t *testing.T) {
	root := t.TempDir()
	_, id, err := AddTicket(root, "Cache warmup", "backend", "")
	if err != nil {
		t.Fatalf("add ticket: %v", err)
	}
	if _, err := MoveCard(root, id, ColumnTodo); err != nil {
		t.Fatalf("move: %v", err)
	}
	res, err := RunTicket(root, allOffered(), id, "claude")
	if err != nil {
		t.Fatalf("run ticket: %v", err)
	}
	if res.E2E {
		t.Fatalf("a backend ticket must not run e2e, got %+v", res)
	}
	if want := []string{StageAnalysis, StageImplement, StageVerification, StageDone}; !equalStrings(res.Stages, want) {
		t.Fatalf("stages = %v, want %v", res.Stages, want)
	}
	if _, err := os.Stat(filepath.Join(root, res.OutDir, e2eDirName, coverageFile)); err == nil {
		t.Fatalf("a backend ticket must not write e2e coverage")
	}
	b, _ := Load(root)
	if findCard(b, id) != ColumnDone {
		t.Fatalf("a run ticket should end in %s, got %s", ColumnDone, findCard(b, id))
	}
}

// RunTicket only advances a ticket the user moved to Todo.
func TestRunTicketRequiresTodo(t *testing.T) {
	root := t.TempDir()
	_, id, err := AddTicket(root, "One way", "", "")
	if err != nil {
		t.Fatalf("add ticket: %v", err)
	}
	if _, err := RunTicket(root, allOffered(), id, "claude"); err == nil {
		t.Fatalf("a ticket not in Todo must not be run")
	}
}

// TodoIDs lists exactly the tickets the user moved to Todo, in board order.
func TestTodoIDs(t *testing.T) {
	root := t.TempDir()
	_, first, err := AddTicket(root, "First", "", "")
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, _, err := AddTicket(root, "Second", "", ""); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := MoveCard(root, first, ColumnTodo); err != nil {
		t.Fatalf("move: %v", err)
	}
	b, _ := Load(root)
	if ids := TodoIDs(b); len(ids) != 1 || ids[0] != first {
		t.Fatalf("TodoIDs = %v, want [%s]", ids, first)
	}
}

// The ticket warning tracks an unfinished rewriting plan: it is shown while a
// curated ticket is unfinished and hidden once every curated ticket is Done. A
// board of only custom tickets never warns.
func TestTicketWarning(t *testing.T) {
	root := t.TempDir()
	if _, err := AddCard(root, goBackend(), "rust", ""); err != nil {
		t.Fatalf("add: %v", err)
	}
	b, _ := Load(root)
	if !TicketWarning(b) {
		t.Fatalf("an unfinished curated ticket should warn")
	}
	if _, err := MoveCard(root, "rust", ColumnTodo); err != nil {
		t.Fatalf("move: %v", err)
	}
	if _, _, err := PickUp(root, goBackend(), "rust", "claude"); err != nil {
		t.Fatalf("pick up: %v", err)
	}
	if _, err := Finish(root, "rust"); err != nil {
		t.Fatalf("finish: %v", err)
	}
	b, _ = Load(root)
	if TicketWarning(b) {
		t.Fatalf("the warning must hide once every curated ticket is Done")
	}
	// A board with only custom tickets never warns.
	root2 := t.TempDir()
	if _, _, err := AddTicket(root2, "Add export button", "frontend", ""); err != nil {
		t.Fatalf("add ticket: %v", err)
	}
	b2, _ := Load(root2)
	if TicketWarning(b2) {
		t.Fatalf("a board of only custom tickets must not warn")
	}
}

// PickUp reports a scaffold failure instead of leaving a half-made board.
func TestPickUpScaffoldError(t *testing.T) {
	root := t.TempDir()
	if _, err := AddCard(root, goBackend(), "rust", ""); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := MoveCard(root, "rust", ColumnTodo); err != nil {
		t.Fatalf("move: %v", err)
	}
	// A regular file where the out directory should be blocks MkdirAll.
	writeFile(t, filepath.Join(Dir(root), outDirName), "blocker")
	if _, _, err := PickUp(root, goBackend(), "rust", "claude"); err == nil {
		t.Fatalf("pick up should fail when the scaffold folder cannot be created")
	}
}

func TestPickUpScaffoldWriteError(t *testing.T) {
	root := t.TempDir()
	if _, err := AddCard(root, goBackend(), "rust", ""); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := MoveCard(root, "rust", ColumnTodo); err != nil {
		t.Fatalf("move: %v", err)
	}
	// A directory where the brief should be written makes WriteFile fail.
	if err := os.MkdirAll(filepath.Join(OutDir(root, "rust"), briefFile), 0o700); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, _, err := PickUp(root, goBackend(), "rust", "claude"); err == nil {
		t.Fatalf("pick up should fail when the brief cannot be written")
	}
}
