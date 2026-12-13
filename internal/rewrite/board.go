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

// The default columns, in board order. A card moves between them as the user
// plans the migration: propose a target, plan it, start it, finish it.
const (
	ColumnProposed = "proposed"
	ColumnPlanned  = "planned"
	ColumnDoing    = "doing"
	ColumnDone     = "done"
)

var defaultColumns = []Column{
	{ID: ColumnProposed, Title: "Proposed"},
	{ID: ColumnPlanned, Title: "Planned"},
	{ID: ColumnDoing, Title: "In progress"},
	{ID: ColumnDone, Title: "Done"},
}

// Card is one offered target placed on the board. The card is the migration,
// identified by the target id, so a target appears at most once.
type Card struct {
	Target  string `json:"target"`
	Note    string `json:"note,omitempty"`
	Updated string `json:"updated,omitempty"`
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

// normalize ensures every default column exists and every column has a title,
// without dropping a column a future version might have added.
func normalize(b Board) Board {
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

// AddCard places an offered target on the board in the given column. It refuses
// a target ctxforge does not offer, so a downgrade can never be added.
func AddCard(root string, f extract.Facts, columnID, targetID, note string) (Board, error) {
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
	for i := range b.Columns {
		if b.Columns[i].ID == columnID {
			b.Columns[i].Cards = append(b.Columns[i].Cards, Card{Target: t.ID, Note: note, Updated: now()})
			return b, save(root, b)
		}
	}
	return Board{}, fmt.Errorf("unknown column %q", columnID)
}

// MoveCard moves the card for a target to another column.
func MoveCard(root, targetID, toColumnID string) (Board, error) {
	b, err := Load(root)
	if err != nil {
		return Board{}, err
	}
	from := findCard(b, targetID)
	if from == "" {
		return Board{}, fmt.Errorf("%s is not on the board", targetID)
	}
	if from == toColumnID {
		return b, nil
	}
	if !hasColumn(b, toColumnID) {
		return Board{}, fmt.Errorf("unknown column %q", toColumnID)
	}
	var card Card
	for i := range b.Columns {
		if b.Columns[i].ID != from {
			continue
		}
		kept := b.Columns[i].Cards[:0]
		for _, c := range b.Columns[i].Cards {
			if c.Target == targetID {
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
	return b, save(root, b)
}

// RemoveCard removes the card for a target from the board.
func RemoveCard(root, targetID string) (Board, error) {
	b, err := Load(root)
	if err != nil {
		return Board{}, err
	}
	if findCard(b, targetID) == "" {
		return Board{}, fmt.Errorf("%s is not on the board", targetID)
	}
	for i := range b.Columns {
		kept := b.Columns[i].Cards[:0]
		for _, c := range b.Columns[i].Cards {
			if c.Target == targetID {
				continue
			}
			kept = append(kept, c)
		}
		b.Columns[i].Cards = kept
	}
	return b, save(root, b)
}

// PlanEntry is one migration the board records: its column, the target, the
// note and the parts of the app the target would own.
type PlanEntry struct {
	Column string   `json:"column"`
	Target Target   `json:"target"`
	Note   string   `json:"note,omitempty"`
	Steps  []string `json:"steps"`
}

// Plan is a plan of record for the board, ordered by column then target. It
// lists what would be rewritten and where; it is not code and nothing runs.
func Plan(b Board) []PlanEntry {
	out := []PlanEntry{}
	for _, col := range b.Columns {
		for _, card := range col.Cards {
			t, ok := TargetByID(card.Target)
			if !ok {
				continue
			}
			out = append(out, PlanEntry{Column: col.Title, Target: t, Note: card.Note, Steps: t.Parts})
		}
	}
	return out
}

func findCard(b Board, target string) string {
	for _, c := range b.Columns {
		for _, card := range c.Cards {
			if card.Target == target {
				return c.ID
			}
		}
	}
	return ""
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

func now() string { return time.Now().UTC().Format(time.RFC3339) }
