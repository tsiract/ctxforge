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

// Load must migrate an older board (proposed/planned), add the default columns
// it does not find, keep a column a future version added, fill a missing title
// and never leave a nil card list.
func TestLoadNormalizesMissingColumnsAndTitles(t *testing.T) {
	root := t.TempDir()
	seed := `{"project":"p","columns":[{"id":"proposed","title":"","cards":null},{"id":"planned","title":"Planned"},{"id":"custom","title":""}]}`
	writeFile(t, filepath.Join(Dir(root), boardFile), seed)

	b, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	byID := map[string]Column{}
	for _, c := range b.Columns {
		byID[c.ID] = c
	}
	for _, want := range []string{ColumnEvaluate, ColumnTodo, ColumnDoing, ColumnDone} {
		if _, ok := byID[want]; !ok {
			t.Fatalf("default column %q should be added; got %+v", want, b.Columns)
		}
	}
	// The legacy ids are migrated onto the current lifecycle, not left behind.
	if _, ok := byID["proposed"]; ok {
		t.Fatalf("the legacy proposed column should be migrated to %s", ColumnEvaluate)
	}
	if byID[ColumnEvaluate].Title != "Evaluate" {
		t.Fatalf("empty title should be filled from the default, got %q", byID[ColumnEvaluate].Title)
	}
	if byID[ColumnTodo].Title != "Planned" {
		t.Fatalf("a migrated title should be kept, got %q", byID[ColumnTodo].Title)
	}
	if byID["custom"].Title != "custom" {
		t.Fatalf("an unknown column keeps its id as the title, got %q", byID["custom"].Title)
	}
	if byID[ColumnEvaluate].Cards == nil {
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

// AddCard and AddTicket surface a corrupt board rather than overwriting it.
func TestAddCardLoadErrors(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(Dir(root), boardFile), "{ broken")
	if _, err := AddCard(root, goBackend(), "rust", ""); err == nil {
		t.Fatalf("add should surface a board load error")
	}
	root2 := t.TempDir()
	writeFile(t, filepath.Join(Dir(root2), boardFile), "{ broken")
	if _, _, err := AddTicket(root2, "A ticket", "", ""); err == nil {
		t.Fatalf("a ticket should surface a board load error")
	}
}

func TestMoveCardErrorPaths(t *testing.T) {
	// Load error.
	root := t.TempDir()
	writeFile(t, filepath.Join(Dir(root), boardFile), "{ broken")
	if _, err := MoveCard(root, "rust", ColumnTodo); err == nil {
		t.Fatalf("move should surface a board load error")
	}
	// Moving to the same column is a no-op.
	root2 := t.TempDir()
	if _, err := AddCard(root2, goBackend(), "rust", ""); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := MoveCard(root2, "rust", ColumnEvaluate); err != nil {
		t.Fatalf("moving to the same column should be a no-op, got %v", err)
	}
	// Unknown destination column.
	root3 := t.TempDir()
	if _, err := AddCard(root3, goBackend(), "rust", ""); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := MoveCard(root3, "rust", "nowhere"); err == nil || !strings.Contains(err.Error(), "unknown column") {
		t.Fatalf("an unknown column should be rejected, got %v", err)
	}
	// A column that holds more than the moving card keeps its other cards.
	root4 := t.TempDir()
	if _, err := AddCard(root4, allOffered(), "rust", ""); err != nil {
		t.Fatalf("add rust: %v", err)
	}
	if _, err := AddCard(root4, allOffered(), "go", ""); err != nil {
		t.Fatalf("add go: %v", err)
	}
	b, err := MoveCard(root4, "rust", ColumnTodo)
	if err != nil {
		t.Fatalf("move rust: %v", err)
	}
	if findCard(b, "go") != ColumnEvaluate || findCard(b, "rust") != ColumnTodo {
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
	if _, err := AddCard(root3, allOffered(), "rust", ""); err != nil {
		t.Fatalf("add rust: %v", err)
	}
	if _, err := AddCard(root3, allOffered(), "go", ""); err != nil {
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

// Picking up one of two Todo tickets must keep the other in Todo.
func TestPickUpKeepsOtherCards(t *testing.T) {
	root := t.TempDir()
	if _, err := AddCard(root, allOffered(), "rust", ""); err != nil {
		t.Fatalf("add rust: %v", err)
	}
	if _, err := AddCard(root, allOffered(), "go", ""); err != nil {
		t.Fatalf("add go: %v", err)
	}
	if _, err := MoveCard(root, "rust", ColumnTodo); err != nil {
		t.Fatalf("move rust: %v", err)
	}
	if _, err := MoveCard(root, "go", ColumnTodo); err != nil {
		t.Fatalf("move go: %v", err)
	}
	b, _, err := PickUp(root, allOffered(), "rust", "claude")
	if err != nil {
		t.Fatalf("pick up: %v", err)
	}
	if findCard(b, "go") != ColumnTodo {
		t.Fatalf("the other ticket should stay in Todo, got %s", findCard(b, "go"))
	}
	if findCard(b, "rust") != ColumnDoing {
		t.Fatalf("the picked-up ticket should move to %s, got %s", ColumnDoing, findCard(b, "rust"))
	}
}

// SetStage records a pipeline stage and rejects an unknown stage or an absent
// card.
func TestSetStageErrorPaths(t *testing.T) {
	// Load error.
	root := t.TempDir()
	writeFile(t, filepath.Join(Dir(root), boardFile), "{ broken")
	if _, err := SetStage(root, "rust", StageAnalysis); err == nil {
		t.Fatalf("set stage should surface a board load error")
	}
	// Not on the board.
	root2 := t.TempDir()
	if _, err := SetStage(root2, "rust", StageAnalysis); err == nil || !strings.Contains(err.Error(), "not on the board") {
		t.Fatalf("setting a stage for an absent card must error, got %v", err)
	}
	// An unknown stage.
	root3 := t.TempDir()
	if _, err := AddCard(root3, allOffered(), "rust", ""); err != nil {
		t.Fatalf("add rust: %v", err)
	}
	if _, err := SetStage(root3, "rust", "bogus"); err == nil || !strings.Contains(err.Error(), "unknown stage") {
		t.Fatalf("an unknown stage must be rejected, got %v", err)
	}
	// A valid stage advances the card while another card on the board is skipped.
	if _, err := AddCard(root3, allOffered(), "go", ""); err != nil {
		t.Fatalf("add go: %v", err)
	}
	b, err := SetStage(root3, "rust", StageImplement)
	if err != nil {
		t.Fatalf("set stage: %v", err)
	}
	card, _ := cardByID(b, "rust")
	if card.State != StageImplement {
		t.Fatalf("state should be %s, got %s", StageImplement, card.State)
	}
	other, _ := cardByID(b, "go")
	if other.State != "" {
		t.Fatalf("the other card must be untouched, got state=%q", other.State)
	}
}

// Finish requires an In Progress ticket.
func TestFinishErrorPaths(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(Dir(root), boardFile), "{ broken")
	if _, err := Finish(root, "rust"); err == nil {
		t.Fatalf("finish should surface a board load error")
	}
	root2 := t.TempDir()
	if _, err := AddCard(root2, allOffered(), "rust", ""); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := Finish(root2, "rust"); err == nil || !strings.Contains(err.Error(), "not In Progress") {
		t.Fatalf("finishing a card that is not In Progress must error, got %v", err)
	}
}

// ReopenCard needs a comment, a card that is Done and a readable board.
func TestReopenCardErrorPaths(t *testing.T) {
	// The comment is checked before anything else.
	if _, err := ReopenCard(t.TempDir(), "rust", "  ", nil); err == nil || !strings.Contains(err.Error(), "requires a comment") {
		t.Fatalf("a reopen without a comment must be rejected, got %v", err)
	}
	// Load error, with a valid comment.
	root := t.TempDir()
	writeFile(t, filepath.Join(Dir(root), boardFile), "{ broken")
	if _, err := ReopenCard(root, "rust", "problem", nil); err == nil {
		t.Fatalf("reopen should surface a board load error")
	}
	// A card that is not Done cannot be reopened.
	root2 := t.TempDir()
	if _, err := AddCard(root2, allOffered(), "rust", ""); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := ReopenCard(root2, "rust", "problem", nil); err == nil || !strings.Contains(err.Error(), "not a Done ticket") {
		t.Fatalf("reopening a card that is not Done must error, got %v", err)
	}
}

// Attachment names are reduced to a safe base name and never overwrite an
// earlier image; an image with no data is skipped.
func TestWriteAttachmentsSanitizesNames(t *testing.T) {
	root := t.TempDir()
	paths, err := writeAttachments(root, "ticket-x", []Attachment{
		{Name: "../../evil.png", Data: []byte("a")},
		{Name: "", Data: []byte("b")},
		{Name: "empty.png"}, // no data: skipped
	})
	if err != nil {
		t.Fatalf("write attachments: %v", err)
	}
	if len(paths) != 2 {
		t.Fatalf("two attachments should be written, got %v", paths)
	}
	for _, p := range paths {
		if strings.Contains(p, "..") {
			t.Fatalf("an attachment path must not traverse: %q", p)
		}
		if _, err := os.Stat(filepath.Join(Dir(root), p)); err != nil {
			t.Fatalf("attachment %q should exist: %v", p, err)
		}
	}
	// A repeated name is uniquified instead of overwriting.
	dup, err := writeAttachments(root, "ticket-x", []Attachment{
		{Name: "evil.png", Data: []byte("1")},
		{Name: "evil.png", Data: []byte("2")},
	})
	if err != nil {
		t.Fatalf("write attachments: %v", err)
	}
	if len(dup) != 2 || dup[0] == dup[1] {
		t.Fatalf("a repeated name must be uniquified, got %v", dup)
	}
}

// Plan carries a card whose target left the catalog with a minimal target
// instead of dropping it.
func TestPlanCarriesUnknownTarget(t *testing.T) {
	root := t.TempDir()
	seed := `{"project":"p","columns":[{"id":"proposed","title":"Proposed","cards":[{"target":"ghost"}]}]}`
	writeFile(t, filepath.Join(Dir(root), boardFile), seed)
	b, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	plan := Plan(b)
	if len(plan) != 1 || plan[0].Target.ID != "ghost" {
		t.Fatalf("an unknown target should be carried with a minimal target, got %+v", plan)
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
	brief := briefMarkdown(f, tgt, "claude", "because reasons", "out/rust", nil)
	for _, want := range []string{"Source root: /src/app", "Platforms: node", "Manifests: go.mod", "Languages: Go", "because reasons"} {
		if !strings.Contains(brief, want) {
			t.Fatalf("brief should contain %q; got:\n%s", want, brief)
		}
	}
}
