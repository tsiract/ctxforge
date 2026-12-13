package rewrite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/extract"
)

// writeFile creates parent directories and writes body, for seeding board state.
func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// allOffered returns empty facts, so every area is absent and every catalog
// target is offered as an addition. It lets a test place two targets on one
// board without tripping the no-downgrade rule.
func allOffered() extract.Facts { return extract.Facts{} }

// Load must add the default columns it does not find, keep a column a future
// version added, fill a missing title and never leave a nil card list.
func TestLoadNormalizesMissingColumnsAndTitles(t *testing.T) {
	root := t.TempDir()
	seed := `{"project":"p","columns":[{"id":"proposed","title":"","cards":null},{"id":"custom","title":""}]}`
	writeFile(t, filepath.Join(Dir(root), boardFile), seed)

	b, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	byID := map[string]Column{}
	for _, c := range b.Columns {
		byID[c.ID] = c
	}
	for _, want := range []string{ColumnProposed, ColumnPlanned, ColumnDoing, ColumnDone} {
		if _, ok := byID[want]; !ok {
			t.Fatalf("default column %q should be added; got %+v", want, b.Columns)
		}
	}
	if byID[ColumnProposed].Title != "Proposed" {
		t.Fatalf("empty title should be filled from the default, got %q", byID[ColumnProposed].Title)
	}
	if byID["custom"].Title != "custom" {
		t.Fatalf("an unknown column keeps its id as the title, got %q", byID["custom"].Title)
	}
	if byID[ColumnProposed].Cards == nil {
		t.Fatalf("a nil card list must be replaced with an empty one")
	}
}

func TestLoadRejectsBadJSON(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(Dir(root), boardFile), "{ not json")
	if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "read rewrite board") {
		t.Fatalf("bad JSON should error with a wrapped message, got %v", err)
	}
}

// A read error that is not "does not exist" must be reported, not masked.
func TestLoadReportsNonNotExistError(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(Dir(root), boardFile), 0o700); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := Load(root); err == nil {
		t.Fatalf("reading a directory as the board file should error")
	}
}

func TestSaveReportsMkdirFailure(t *testing.T) {
	root := t.TempDir()
	// A regular file where the .ai-context directory should be blocks MkdirAll.
	writeFile(t, filepath.Join(root, ".ai-context"), "not a directory")
	if err := save(root, EmptyBoard()); err == nil {
		t.Fatalf("save should fail when the directory cannot be created")
	}
}

func TestSaveReportsWriteFailure(t *testing.T) {
	root := t.TempDir()
	// A directory where the temp file should go makes the atomic write fail.
	if err := os.MkdirAll(filepath.Join(Dir(root), boardFile+".tmp"), 0o700); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := save(root, EmptyBoard()); err == nil {
		t.Fatalf("save should fail when the temp file cannot be written")
	}
}

func TestAddCardLoadAndColumnErrors(t *testing.T) {
	// A corrupt board file surfaces the load error.
	root := t.TempDir()
	writeFile(t, filepath.Join(Dir(root), boardFile), "{ broken")
	if _, err := AddCard(root, goBackend(), ColumnProposed, "rust", ""); err == nil {
		t.Fatalf("add should surface a board load error")
	}
	// An unknown column is rejected after the target is validated.
	root2 := t.TempDir()
	if _, err := AddCard(root2, goBackend(), "nowhere", "rust", ""); err == nil || !strings.Contains(err.Error(), "unknown column") {
		t.Fatalf("an unknown column should be rejected, got %v", err)
	}
}

func TestMoveCardErrorPaths(t *testing.T) {
	// Load error.
	root := t.TempDir()
	writeFile(t, filepath.Join(Dir(root), boardFile), "{ broken")
	if _, err := MoveCard(root, "rust", ColumnDone); err == nil {
		t.Fatalf("move should surface a board load error")
	}
	// Moving to the same column is a no-op.
	root2 := t.TempDir()
	if _, err := AddCard(root2, goBackend(), ColumnProposed, "rust", ""); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := MoveCard(root2, "rust", ColumnProposed); err != nil {
		t.Fatalf("moving to the same column should be a no-op, got %v", err)
	}
	// Unknown destination column.
	root3 := t.TempDir()
	if _, err := AddCard(root3, goBackend(), ColumnProposed, "rust", ""); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := MoveCard(root3, "rust", "nowhere"); err == nil || !strings.Contains(err.Error(), "unknown column") {
		t.Fatalf("an unknown column should be rejected, got %v", err)
	}
	// A column that holds more than the moving card keeps its other cards.
	root4 := t.TempDir()
	if _, err := AddCard(root4, allOffered(), ColumnProposed, "rust", ""); err != nil {
		t.Fatalf("add rust: %v", err)
	}
	if _, err := AddCard(root4, allOffered(), ColumnProposed, "go", ""); err != nil {
		t.Fatalf("add go: %v", err)
	}
	b, err := MoveCard(root4, "rust", ColumnDoing)
	if err != nil {
		t.Fatalf("move rust: %v", err)
	}
	if findCard(b, "go") != ColumnProposed || findCard(b, "rust") != ColumnDoing {
		t.Fatalf("only the moved card should leave; got rust=%s go=%s", findCard(b, "rust"), findCard(b, "go"))
	}
}

func TestRemoveCardErrorPaths(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(Dir(root), boardFile), "{ broken")
	if _, err := RemoveCard(root, "rust"); err == nil {
		t.Fatalf("remove should surface a board load error")
	}
	root2 := t.TempDir()
	if _, err := RemoveCard(root2, "rust"); err == nil || !strings.Contains(err.Error(), "not on the board") {
		t.Fatalf("removing a card that is absent should error, got %v", err)
	}
	// Removing one card keeps the others.
	root3 := t.TempDir()
	if _, err := AddCard(root3, allOffered(), ColumnProposed, "rust", ""); err != nil {
		t.Fatalf("add rust: %v", err)
	}
	if _, err := AddCard(root3, allOffered(), ColumnProposed, "go", ""); err != nil {
		t.Fatalf("add go: %v", err)
	}
	b, err := RemoveCard(root3, "rust")
	if err != nil {
		t.Fatalf("remove rust: %v", err)
	}
	if findCard(b, "rust") != "" || findCard(b, "go") == "" {
		t.Fatalf("only the removed card should leave; got rust=%s go=%s", findCard(b, "rust"), findCard(b, "go"))
	}
}

func TestHandoffErrorPaths(t *testing.T) {
	root := t.TempDir()
	if _, _, err := Handoff(root, goBackend(), "ghost", "claude"); err == nil {
		t.Fatalf("an unknown target must be rejected")
	}
	// An agent is required.
	root2 := t.TempDir()
	if _, err := AddCard(root2, goBackend(), ColumnProposed, "rust", ""); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, _, err := Handoff(root2, goBackend(), "rust", "  "); err == nil || !strings.Contains(err.Error(), "agent is required") {
		t.Fatalf("an empty agent must be rejected, got %v", err)
	}
	// Load error.
	root3 := t.TempDir()
	writeFile(t, filepath.Join(Dir(root3), boardFile), "{ broken")
	if _, _, err := Handoff(root3, goBackend(), "rust", "claude"); err == nil {
		t.Fatalf("handoff should surface a board load error")
	}
	// Target not yet on the board.
	root4 := t.TempDir()
	if _, _, err := Handoff(root4, goBackend(), "rust", "claude"); err == nil || !strings.Contains(err.Error(), "not on the board") {
		t.Fatalf("handing off a card that is absent must error, got %v", err)
	}
}

func TestHandoffScaffoldError(t *testing.T) {
	root := t.TempDir()
	if _, err := AddCard(root, goBackend(), ColumnProposed, "rust", ""); err != nil {
		t.Fatalf("add: %v", err)
	}
	// A regular file where the out directory should be blocks MkdirAll.
	writeFile(t, filepath.Join(Dir(root), outDirName), "blocker")
	if _, _, err := Handoff(root, goBackend(), "rust", "claude"); err == nil {
		t.Fatalf("handoff should fail when the scaffold folder cannot be created")
	}
}

func TestHandoffScaffoldWriteError(t *testing.T) {
	root := t.TempDir()
	if _, err := AddCard(root, goBackend(), ColumnProposed, "rust", ""); err != nil {
		t.Fatalf("add: %v", err)
	}
	// A directory where the brief should be written makes WriteFile fail.
	if err := os.MkdirAll(filepath.Join(OutDir(root, "rust"), briefFile), 0o700); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, _, err := Handoff(root, goBackend(), "rust", "claude"); err == nil {
		t.Fatalf("handoff should fail when the brief cannot be written")
	}
}

// Handing off one of two cards must keep the other on the board.
func TestHandoffKeepsOtherCards(t *testing.T) {
	root := t.TempDir()
	if _, err := AddCard(root, allOffered(), ColumnProposed, "rust", ""); err != nil {
		t.Fatalf("add rust: %v", err)
	}
	if _, err := AddCard(root, allOffered(), ColumnProposed, "go", ""); err != nil {
		t.Fatalf("add go: %v", err)
	}
	b, _, err := Handoff(root, allOffered(), "rust", "claude")
	if err != nil {
		t.Fatalf("handoff: %v", err)
	}
	if findCard(b, "go") != ColumnProposed {
		t.Fatalf("the other card should stay put, got %s", findCard(b, "go"))
	}
	if findCard(b, "rust") != ColumnDoing {
		t.Fatalf("the handed-off card should move to %s, got %s", ColumnDoing, findCard(b, "rust"))
	}
}

func TestSetStateErrorPaths(t *testing.T) {
	// Load error.
	root := t.TempDir()
	writeFile(t, filepath.Join(Dir(root), boardFile), "{ broken")
	if _, err := SetState(root, "rust", StateRunning); err == nil {
		t.Fatalf("set state should surface a board load error")
	}
	// Not on the board.
	root2 := t.TempDir()
	if _, err := SetState(root2, "rust", StateRunning); err == nil || !strings.Contains(err.Error(), "not on the board") {
		t.Fatalf("setting state for an absent card must error, got %v", err)
	}
	// A board with another card exercises the skip branch while the state of
	// the handed-off card advances.
	root3 := t.TempDir()
	if _, err := AddCard(root3, allOffered(), ColumnProposed, "rust", ""); err != nil {
		t.Fatalf("add rust: %v", err)
	}
	if _, err := AddCard(root3, allOffered(), ColumnProposed, "go", ""); err != nil {
		t.Fatalf("add go: %v", err)
	}
	if _, _, err := Handoff(root3, allOffered(), "rust", "claude"); err != nil {
		t.Fatalf("handoff: %v", err)
	}
	b, err := SetState(root3, "rust", StateDone)
	if err != nil {
		t.Fatalf("set state: %v", err)
	}
	if card, _ := cardByTarget(b, "rust"); card.State != StateDone {
		t.Fatalf("state should be %s, got %s", StateDone, card.State)
	}
}

// Plan skips a card whose target is no longer in the catalog instead of
// inventing an entry.
func TestPlanSkipsUnknownTarget(t *testing.T) {
	root := t.TempDir()
	seed := `{"project":"p","columns":[{"id":"proposed","title":"Proposed","cards":[{"target":"ghost"}]}]}`
	writeFile(t, filepath.Join(Dir(root), boardFile), seed)
	b, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if plan := Plan(b); len(plan) != 0 {
		t.Fatalf("an unknown target must not appear in the plan, got %+v", plan)
	}
}

// tokens gathers signals from platforms, manifests and dependencies; the
// display fallback renders a signal with no friendly name unchanged.
func TestTokensFromPlatformsManifestsDeps(t *testing.T) {
	f := extract.Facts{
		Languages:    []extract.Count{{Name: "Java"}, {Name: "Go"}},
		Platforms:    []extract.Platform{{ID: "node", Name: "Node.js", Kind: "runtime"}},
		Manifests:    []extract.Manifest{{Kind: "java-maven"}},
		Dependencies: []extract.Dep{{Names: []string{"spring-boot"}}},
	}
	set := tokens(f)
	for _, want := range []string{"java", "go", "node", "node.js", "runtime", "java-maven", "spring-boot"} {
		if !set[want] {
			t.Fatalf("token %q should be collected; got %v", want, set)
		}
	}
	if got := displaySignal("not-a-mapped-signal"); got != "not-a-mapped-signal" {
		t.Fatalf("an unmapped signal should render unchanged, got %q", got)
	}
}

// With two present areas, Suggest sorts the reported source list.
func TestSuggestSortsMultipleSourceAreas(t *testing.T) {
	f := extract.Facts{
		Languages: []extract.Count{{Name: "Java"}, {Name: "Go"}},
		Platforms: []extract.Platform{{ID: "react", Name: "React", Kind: "library"}},
	}
	s := Suggest(f)
	if len(s.Source) < 2 {
		t.Fatalf("two areas should be reported, got %+v", s.Source)
	}
	for i := 1; i < len(s.Source); i++ {
		if s.Source[i-1].Area > s.Source[i].Area {
			t.Fatalf("source areas should be sorted, got %+v", s.Source)
		}
	}
}

// briefMarkdown records the source root, platforms and manifests it was given.
func TestBriefMarkdownIncludesFacts(t *testing.T) {
	f := extract.Facts{
		Root:      "/src/app",
		Languages: []extract.Count{{Name: "Go"}},
		Platforms: []extract.Platform{{Name: "node"}},
		Manifests: []extract.Manifest{{Path: "go.mod"}},
	}
	tgt, _ := TargetByID("rust")
	brief := briefMarkdown(f, tgt, "claude", "because reasons", "out/rust")
	for _, want := range []string{"Source root: /src/app", "Platforms: node", "Manifests: go.mod", "Languages: Go", "because reasons"} {
		if !strings.Contains(brief, want) {
			t.Fatalf("brief should contain %q; got:\n%s", want, brief)
		}
	}
}
