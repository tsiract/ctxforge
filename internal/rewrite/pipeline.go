package rewrite

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/tsiract/ctxforge/internal/extract"
)

// The scheduler's side of the board. It picks up the tickets a user moved to
// Todo and drives them, deterministically, through the pipeline the AI workflow
// runs — analysis, implement, verification, then e2e for a front-end ticket — to
// Done. ctxforge writes no source code: it advances board state, scaffolds the
// output folder and records the e2e coverage the screenshots must show.

const (
	e2eDirName   = "e2e"
	coverageFile = "coverage.json"
)

// PipelineResult is what one scheduler pass did to a ticket.
type PipelineResult struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Area        string   `json:"area"`
	E2E         bool     `json:"e2e"`         // the e2e stage (and screenshots) applies
	Stages      []string `json:"stages"`      // the stages that ran, in order
	Screenshots []string `json:"screenshots"` // the pages an e2e run must capture (front end only)
	OutDir      string   `json:"outDir"`
}

// e2eCoverage is the deterministic record of the end-to-end stage for a ticket,
// written into its output folder. It names exactly what an e2e run must cover
// and screenshot. The actual capture is done by the external runner (the n8n
// workflow or the handed-off agent); ctxforge never invents an image.
type e2eCoverage struct {
	Ticket   string   `json:"ticket"`
	Title    string   `json:"title"`
	Area     string   `json:"area"`
	Frontend bool     `json:"frontend"`
	Targets  []string `json:"targets"`
	Note     string   `json:"note,omitempty"`
	At       string   `json:"at"`
}

// TodoIDs returns the ids of the tickets currently in the Todo column, in board
// order. The scheduler drives them; the user only ever puts them there.
func TodoIDs(b Board) []string {
	var out []string
	for _, col := range b.Columns {
		if col.ID != ColumnTodo {
			continue
		}
		for _, c := range col.Cards {
			out = append(out, c.ID)
		}
	}
	return out
}

// RunTicket advances one Todo ticket through the pipeline and returns what it
// did. The user moving a ticket to Todo is what triggers it; everything after is
// deterministic. It errors when the ticket is not in Todo.
func RunTicket(root string, f extract.Facts, id, agent string) (PipelineResult, error) {
	_, sc, err := PickUp(root, f, id, agent)
	if err != nil {
		return PipelineResult{}, err
	}
	board, err := Load(root)
	if err != nil {
		return PipelineResult{}, err
	}
	card, ok := cardByID(board, id)
	if !ok {
		return PipelineResult{}, fmt.Errorf("%s is not on the board", id)
	}
	res := PipelineResult{ID: id, Title: card.Label(), Area: areaOf(card), OutDir: sc.Rel}
	for _, stage := range Stages(card) {
		if stage == StageDone {
			if _, err := Finish(root, id); err != nil {
				return res, err
			}
			res.Stages = append(res.Stages, StageDone)
			break
		}
		if _, err := SetStage(root, id, stage); err != nil {
			return res, err
		}
		res.Stages = append(res.Stages, stage)
		if stage == StageE2E {
			targets, err := writeE2ECoverage(root, card, sc.Dir)
			if err != nil {
				return res, err
			}
			res.E2E = true
			res.Screenshots = targets
		}
	}
	return res, nil
}

// writeE2ECoverage records the deterministic coverage the e2e stage must show for
// a front-end ticket and returns the targets a screenshot is required for.
func writeE2ECoverage(root string, c Card, outDir string) ([]string, error) {
	targets := coverageTargets(c)
	dir := filepath.Join(outDir, e2eDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	cov := e2eCoverage{
		Ticket:   c.ID,
		Title:    c.Label(),
		Area:     areaOf(c),
		Frontend: true,
		Targets:  targets,
		Note:     "the external e2e runner (n8n workflow or handed-off agent) captures a screenshot of each target; ctxforge records the coverage only",
		At:       now(),
	}
	data, err := json.MarshalIndent(cov, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, coverageFile), append(data, '\n'), 0o600); err != nil {
		return nil, err
	}
	return targets, nil
}

// coverageTargets is the deterministic list of pages/parts an e2e run must
// capture: the curated target's parts, or the ticket's own title when it has
// none. The same ticket always yields the same list.
func coverageTargets(c Card) []string {
	if t, ok := TargetByID(c.Target); ok && len(t.Parts) > 0 {
		return append([]string{}, t.Parts...)
	}
	return []string{c.Label()}
}
