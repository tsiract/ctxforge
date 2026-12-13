package rewrite

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tsiract/ctxforge/internal/extract"
)

// DirName is the folder, under .ai-context, that holds the rewrite board.
const DirName = "rewrite"

const boardFile = "board.json"

// The board columns, in order, are the ticket's lifecycle. A ticket starts in
// Evaluate; the user hands it to the AI queue by moving it to Todo; the AI (the
// scheduler and the external agent) drives Todo -> In Progress -> Done. The only
// moves a user makes are Evaluate -> Todo and Done -> In Progress (a reopen,
// which requires a reason).
const (
	ColumnEvaluate = "evaluate"
	ColumnTodo     = "todo"
	ColumnDoing    = "doing"
	ColumnDone     = "done"
)

// Pipeline stages, mirroring the AI workflow (analysis, implement, verification,
// then e2e). A card carries its current stage while it is In Progress. "queued"
// means the scheduler has not started it; "done" means the pipeline finished.
const (
	StageQueued       = "queued"
	StageAnalysis     = "analysis"
	StageImplement    = "implement"
	StageVerification = "verification"
	StageE2E          = "e2e"
	StageDone         = "done"
)

var defaultColumns = []Column{
	{ID: ColumnEvaluate, Title: "Evaluate"},
	{ID: ColumnTodo, Title: "Todo"},
	{ID: ColumnDoing, Title: "In Progress"},
	{ID: ColumnDone, Title: "Done"},
}

// legacyColumn maps a column id from an older board onto the current set so an
// existing .ai-context/rewrite/board.json keeps working.
func legacyColumn(id string) string {
	switch id {
	case "proposed":
		return ColumnEvaluate
	case "planned":
		return ColumnTodo
	}
	return id
}

// Comment is a note recorded against a card. It is written when a Done ticket is
// moved back to In Progress: the user must say what went wrong, and may attach
// images. Images are stored beside the board and referenced by relative path.
type Comment struct {
	Text   string   `json:"text"`
	Images []string `json:"images,omitempty"`
	At     string   `json:"at"`
}

// Attachment is one image a user attaches to a reopen comment. Name is a file
// name only (no path); Data is the raw image bytes.
type Attachment struct {
	Name string
	Data []byte
}

// Card is one ticket on the board. A curated migration is identified by its
// catalog target; a user-created ticket has Custom set and its own Title and
// Area. ID is the board-wide key (the target id, or a slug for a ticket).
type Card struct {
	ID       string    `json:"id"`
	Target   string    `json:"target,omitempty"` // curated target id; empty for a ticket
	Title    string    `json:"title,omitempty"`  // display title (target label or ticket title)
	Area     string    `json:"area,omitempty"`   // backend|data|frontend|mobile|edge|desktop
	Custom   bool      `json:"custom,omitempty"` // a user-created ticket, not a curated target
	Note     string    `json:"note,omitempty"`
	Agent    string    `json:"agent,omitempty"`
	State    string    `json:"state,omitempty"` // pipeline stage while In Progress
	OutDir   string    `json:"outDir,omitempty"`
	Comments []Comment `json:"comments,omitempty"`
	Updated  string    `json:"updated,omitempty"`
}

// Label is the human-readable name of a card.
func (c Card) Label() string {
	if c.Title != "" {
		return c.Title
	}
	if t, ok := TargetByID(c.Target); ok {
		return t.Label
	}
	return c.ID
}

// Column is one Kanban column of the board.
type Column struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Cards []Card `json:"cards"`
}

// Board is the whole rewrite Kanban for one project. It is stored as a project
// file so the CLI, the tooling UI and the analysis all read one source of truth.
type Board struct {
	Project string   `json:"project"`
	Columns []Column `json:"columns"`
}

// Dir returns the rewrite directory for a project root.
func Dir(root string) string { return filepath.Join(root, ".ai-context", DirName) }

// EmptyBoard returns a board with the default columns and no cards.
func EmptyBoard() Board {
	cols := make([]Column, len(defaultColumns))
	for i, c := range defaultColumns {
		cols[i] = Column{ID: c.ID, Title: c.Title, Cards: []Card{}}
	}
	return Board{Columns: cols}
}

// Load reads the board from .ai-context/rewrite/board.json. A missing file is
// not an error: it returns an empty board, so the UI opens before anything is
// planned.
func Load(root string) (Board, error) {
	data, err := os.ReadFile(filepath.Join(Dir(root), boardFile))
	if err != nil {
		if os.IsNotExist(err) {
			return EmptyBoard(), nil
		}
		return Board{}, err
	}
	var b Board
	if err := json.Unmarshal(data, &b); err != nil {
		return Board{}, fmt.Errorf("read rewrite board: %w", err)
	}
	return normalize(b), nil
}

// save writes the board atomically so a crash cannot truncate it.
func save(root string, b Board) error {
	dir := Dir(root)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := filepath.Join(dir, boardFile+".tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, boardFile))
}

// normalize migrates an older board (proposed/planned columns), ensures every
// default column exists, fills a card's id/title, and never leaves a nil list.
func normalize(b Board) Board {
	// Merge legacy ids into the current columns, preserving order.
	merged := map[string]*Column{}
	var order []string
	for _, c := range b.Columns {
		id := legacyColumn(c.ID)
		col, ok := merged[id]
		if !ok {
			col = &Column{ID: id}
			merged[id] = col
			order = append(order, id)
		}
		if c.Title != "" {
			col.Title = c.Title
		}
		col.Cards = append(col.Cards, c.Cards...)
	}
	cols := make([]Column, 0, len(order))
	for _, id := range order {
		cols = append(cols, *merged[id])
	}
	b.Columns = cols

	seen := map[string]bool{}
	for _, c := range b.Columns {
		seen[c.ID] = true
	}
	for _, d := range defaultColumns {
		if !seen[d.ID] {
			b.Columns = append(b.Columns, Column{ID: d.ID, Title: d.Title, Cards: []Card{}})
		}
	}
	for i := range b.Columns {
		if b.Columns[i].Cards == nil {
			b.Columns[i].Cards = []Card{}
		}
		if b.Columns[i].Title == "" {
			b.Columns[i].Title = columnTitle(b.Columns[i].ID)
		}
		for j := range b.Columns[i].Cards {
			c := &b.Columns[i].Cards[j]
			if c.ID == "" {
				c.ID = c.Target // a legacy curated card had no id of its own
			}
			if c.Title == "" {
				c.Title = c.Label()
			}
			if c.Area == "" {
				c.Area = areaOf(*c)
			}
		}
	}
	return b
}

func columnTitle(id string) string {
	for _, c := range defaultColumns {
		if c.ID == id {
			return c.Title
		}
	}
	return id
}

// areaOf resolves a card's area: the ticket's own Area, else the catalog
// target's area.
func areaOf(c Card) string {
	if c.Area != "" {
		return c.Area
	}
	if t, ok := TargetByID(c.Target); ok {
		return t.Area
	}
	return ""
}

// AddCard places a curated target on the board in Evaluate. It refuses a target
// ctxforge does not offer, so a downgrade can never be added.
func AddCard(root string, f extract.Facts, targetID, note string) (Board, error) {
	t, ok := TargetByID(strings.TrimSpace(targetID))
	if !ok {
		return Board{}, fmt.Errorf("unknown target %q", targetID)
	}
	offer, ok := offerFor(f, t.ID)
	if !ok {
		return Board{}, fmt.Errorf("%s is not offered: the project already meets or beats it in that area", t.Label)
	}
	note = strings.TrimSpace(note)
	if note == "" {
		note = offer.Reason
	}
	b, err := Load(root)
	if err != nil {
		return Board{}, err
	}
	if findCard(b, t.ID) != "" {
		return Board{}, fmt.Errorf("%s is already on the board", t.Label)
	}
	card := Card{ID: t.ID, Target: t.ID, Title: t.Label, Area: t.Area, Note: note, Updated: now()}
	return b, appendTo(root, b, ColumnEvaluate, card)
}

// AddTicket creates a user-authored ticket in Evaluate. A ticket is not a curated
// target: it can name anything, in any area, which is why the UI warns that it
// can alter the original rewriting plan.
func AddTicket(root, title, area, note string) (Board, string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Board{}, "", fmt.Errorf("a ticket needs a title")
	}
	area = strings.TrimSpace(strings.ToLower(area))
	b, err := Load(root)
	if err != nil {
		return Board{}, "", err
	}
	id := uniqueTicketID(b, title)
	card := Card{ID: id, Title: title, Area: area, Custom: true, Note: strings.TrimSpace(note), Updated: now()}
	return b, id, appendTo(root, b, ColumnEvaluate, card)
}

// appendTo appends a card to a column and saves the board.
func appendTo(root string, b Board, columnID string, card Card) error {
	for i := range b.Columns {
		if b.Columns[i].ID == columnID {
			b.Columns[i].Cards = append(b.Columns[i].Cards, card)
			return save(root, b)
		}
	}
	return fmt.Errorf("unknown column %q", columnID)
}

// MoveCard is the only user-driven move: Evaluate -> Todo, which hands the
// ticket to the AI queue. Everything else is refused; the AI drives the rest of
// the pipeline, and a Done ticket is reopened through ReopenCard.
func MoveCard(root, id, toColumnID string) (Board, error) {
	b, err := Load(root)
	if err != nil {
		return Board{}, err
	}
	from := findCard(b, id)
	if from == "" {
		return Board{}, fmt.Errorf("%s is not on the board", id)
	}
	if from == toColumnID {
		return b, nil
	}
	if !hasColumn(b, toColumnID) {
		return Board{}, fmt.Errorf("unknown column %q", toColumnID)
	}
	switch {
	case from == ColumnEvaluate && toColumnID == ColumnTodo:
		return b, moveCard(root, b, id, toColumnID)
	case from == ColumnDone && toColumnID == ColumnDoing:
		return Board{}, fmt.Errorf("reopening a Done ticket needs a reason; use the reopen action")
	default:
		return Board{}, fmt.Errorf("a user can only move a ticket from Evaluate to Todo; the AI drives Todo, In Progress and Done")
	}
}

// ReopenCard moves a Done ticket back to In Progress. The user must state the
// problem; images are optional. The ticket is re-queued so the scheduler picks
// it up again.
func ReopenCard(root, id, comment string, images []Attachment) (Board, error) {
	comment = strings.TrimSpace(comment)
	if comment == "" {
		return Board{}, fmt.Errorf("reopening a Done ticket requires a comment explaining the problem")
	}
	b, err := Load(root)
	if err != nil {
		return Board{}, err
	}
	if findCard(b, id) != ColumnDone {
		return Board{}, fmt.Errorf("%s is not a Done ticket", id)
	}
	paths, err := writeAttachments(root, id, images)
	if err != nil {
		return Board{}, err
	}
	if err := moveCard(root, b, id, ColumnDoing); err != nil {
		return Board{}, err
	}
	for i := range b.Columns {
		for j := range b.Columns[i].Cards {
			c := &b.Columns[i].Cards[j]
			if c.ID != id {
				continue
			}
			c.State = StageQueued
			c.Comments = append(c.Comments, Comment{Text: comment, Images: paths, At: now()})
			c.Updated = now()
		}
	}
	return b, save(root, b)
}

// PickUp starts a Todo ticket: it moves to In Progress, records where it will be
// recreated, and is queued for the pipeline. It is what the scheduler calls when
// it picks up a ticket the user moved to Todo.
func PickUp(root string, f extract.Facts, id, agent string) (Board, Scaffold, error) {
	b, err := Load(root)
	if err != nil {
		return Board{}, Scaffold{}, err
	}
	card, ok := cardByID(b, id)
	if !ok {
		return Board{}, Scaffold{}, fmt.Errorf("%s is not on the board", id)
	}
	if findCard(b, id) != ColumnTodo {
		return Board{}, Scaffold{}, fmt.Errorf("%s is not in Todo", id)
	}
	sc, err := newScaffold(root, f, scaffoldTarget(card), strings.TrimSpace(agent), card.Note)
	if err != nil {
		return Board{}, Scaffold{}, err
	}
	if err := moveCard(root, b, id, ColumnDoing); err != nil {
		return Board{}, Scaffold{}, err
	}
	for i := range b.Columns {
		for j := range b.Columns[i].Cards {
			c := &b.Columns[i].Cards[j]
			if c.ID != id {
				continue
			}
			if c.Agent == "" {
				c.Agent = strings.TrimSpace(agent)
			}
			c.State = StageQueued
			c.OutDir = sc.Rel
			c.Updated = now()
		}
	}
	return b, sc, save(root, b)
}

// SetStage records the pipeline stage of an In Progress ticket.
func SetStage(root, id, stage string) (Board, error) {
	switch stage {
	case StageQueued, StageAnalysis, StageImplement, StageVerification, StageE2E, StageDone:
	default:
		return Board{}, fmt.Errorf("unknown stage %q", stage)
	}
	b, err := Load(root)
	if err != nil {
		return Board{}, err
	}
	if findCard(b, id) == "" {
		return Board{}, fmt.Errorf("%s is not on the board", id)
	}
	for i := range b.Columns {
		for j := range b.Columns[i].Cards {
			c := &b.Columns[i].Cards[j]
			if c.ID == id {
				c.State = stage
				c.Updated = now()
			}
		}
	}
	return b, save(root, b)
}

// Finish completes the pipeline: the ticket moves to Done.
func Finish(root, id string) (Board, error) {
	b, err := Load(root)
	if err != nil {
		return Board{}, err
	}
	if findCard(b, id) != ColumnDoing {
		return Board{}, fmt.Errorf("%s is not In Progress", id)
	}
	if err := moveCard(root, b, id, ColumnDone); err != nil {
		return Board{}, err
	}
	for i := range b.Columns {
		for j := range b.Columns[i].Cards {
			c := &b.Columns[i].Cards[j]
			if c.ID == id {
				c.State = StageDone
				c.Updated = now()
			}
		}
	}
	return b, save(root, b)
}

// RemoveCard removes the card from the board.
func RemoveCard(root, id string) (Board, error) {
	b, err := Load(root)
	if err != nil {
		return Board{}, err
	}
	if findCard(b, id) == "" {
		return Board{}, fmt.Errorf("%s is not on the board", id)
	}
	for i := range b.Columns {
		kept := b.Columns[i].Cards[:0]
		for _, c := range b.Columns[i].Cards {
			if c.ID == id {
				continue
			}
			kept = append(kept, c)
		}
		b.Columns[i].Cards = kept
	}
	return b, save(root, b)
}

// moveCard relocates a card within an already-loaded board and saves it.
func moveCard(root string, b Board, id, toColumnID string) error {
	var card Card
	for i := range b.Columns {
		if b.Columns[i].ID == "" {
			continue
		}
		kept := b.Columns[i].Cards[:0]
		for _, c := range b.Columns[i].Cards {
			if c.ID == id {
				card = c
				continue
			}
			kept = append(kept, c)
		}
		b.Columns[i].Cards = kept
	}
	card.Updated = now()
	for i := range b.Columns {
		if b.Columns[i].ID == toColumnID {
			b.Columns[i].Cards = append(b.Columns[i].Cards, card)
		}
	}
	return save(root, b)
}

// IsFrontend reports whether a ticket touches the front end. The e2e stage only
// runs, and only captures screenshots, for a front-end ticket — that is the
// deterministic rule.
func IsFrontend(c Card) bool { return areaOf(c) == "frontend" }

// Stages returns the deterministic pipeline for a ticket: analysis, implement
// and verification, then e2e only for a front-end ticket, then done.
func Stages(c Card) []string {
	out := []string{StageAnalysis, StageImplement, StageVerification}
	if IsFrontend(c) {
		out = append(out, StageE2E)
	}
	return append(out, StageDone)
}

// TicketWarning reports whether creating a custom ticket would alter an
// unfinished rewriting plan. It is false once every curated ticket is Done (or
// when there is no curated ticket at all), so the UI hides the warning.
func TicketWarning(b Board) bool {
	for _, col := range b.Columns {
		if col.ID == ColumnDone {
			continue
		}
		for _, c := range col.Cards {
			if !c.Custom {
				return true
			}
		}
	}
	return false
}

// PlanEntry is one migration or ticket the board records.
type PlanEntry struct {
	ID       string    `json:"id"`
	Column   string    `json:"column"`
	Title    string    `json:"title"`
	Custom   bool      `json:"custom"`
	Area     string    `json:"area,omitempty"`
	Target   Target    `json:"target"`
	Note     string    `json:"note,omitempty"`
	Agent    string    `json:"agent,omitempty"`
	State    string    `json:"state,omitempty"`
	OutDir   string    `json:"outDir,omitempty"`
	Comments []Comment `json:"comments,omitempty"`
	Steps    []string  `json:"steps"`
}

// Plan is a plan of record for the board, ordered by column then card. It lists
// what would be rewritten, where it is built and who it is handed to; it is not
// code and nothing runs.
func Plan(b Board) []PlanEntry {
	out := []PlanEntry{}
	for _, col := range b.Columns {
		for _, card := range col.Cards {
			t, ok := TargetByID(card.Target)
			if !ok {
				// A user ticket has no catalog entry; carry a minimal target.
				t = Target{ID: card.ID, Label: card.Label(), Area: areaOf(card)}
			}
			steps := t.Parts
			if card.Custom {
				steps = Stages(card)
			}
			out = append(out, PlanEntry{
				ID: card.ID, Column: col.Title, Title: card.Label(), Custom: card.Custom,
				Area: areaOf(card), Target: t, Note: card.Note, Agent: card.Agent,
				State: card.State, OutDir: card.OutDir, Comments: card.Comments, Steps: steps,
			})
		}
	}
	return out
}

func findCard(b Board, id string) string {
	for _, c := range b.Columns {
		for _, card := range c.Cards {
			if card.ID == id {
				return c.ID
			}
		}
	}
	return ""
}

func cardByID(b Board, id string) (Card, bool) {
	for _, c := range b.Columns {
		for _, card := range c.Cards {
			if card.ID == id {
				return card, true
			}
		}
	}
	return Card{}, false
}

func hasColumn(b Board, id string) bool {
	for _, c := range b.Columns {
		if c.ID == id {
			return true
		}
	}
	return false
}

// offerFor returns the offer the board may place, if the target is offered.
func offerFor(f extract.Facts, id string) (Offer, bool) {
	for _, o := range Suggest(f).Offers {
		if o.Target.ID == id {
			return o, true
		}
	}
	return Offer{}, false
}

// uniqueTicketID builds a stable, readable id for a ticket from its title,
// suffixing a counter if that id is already taken on the board.
func uniqueTicketID(b Board, title string) string {
	base := "ticket-" + slug(title)
	if base == "ticket-" {
		base = "ticket"
	}
	id := base
	for n := 2; findCard(b, id) != ""; n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	return id
}

// slug lowercases and reduces a title to [a-z0-9-].
func slug(s string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		default:
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }
