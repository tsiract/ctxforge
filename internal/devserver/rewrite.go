package devserver

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/tsiract/ctxforge/internal/extract"
	"github.com/tsiract/ctxforge/internal/registry"
	"github.com/tsiract/ctxforge/internal/rewrite"
)

// The tooling UI mirrors the CLI for migrations too. The board is a Kanban of
// curated targets; the UI shows what ctxforge offers (upgrades only) and records
// the user's planning moves. Handing a card off to an AI scaffolds the new
// project folder and queues the work on the board; ctxforge rewrites no code and
// can never place a downgrade: rewrite.AddCard enforces the upgrade rule.

// rewriteAgent is one AI tool a card can be handed to.
type rewriteAgent struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Present bool   `json:"present"` // the tool's project directory exists
}

// rewriteAgents lists the AI tools a card can be handed to, marking the ones
// already present in the project so the UI can default sensibly.
func (s *Server) rewriteAgents() []rewriteAgent {
	out := make([]rewriteAgent, 0)
	for _, t := range registry.All() {
		out = append(out, rewriteAgent{ID: t.ID, Label: t.DisplayName, Present: dirExists(filepath.Join(s.root, t.ProjectDirectory))})
	}
	return out
}

// handleRewriteGet returns everything the board view needs at once: the
// suggestion from the project's facts, the curated catalog, the board, the
// derived plan and the AI agents a card can be handed to.
func (s *Server) handleRewriteGet(w http.ResponseWriter, r *http.Request) {
	facts, err := extract.Extract(s.root, extract.Options{MaxFiles: 20000})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	board, err := rewrite.Load(s.root)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"suggestion":   rewrite.Suggest(facts),
		"catalog":      rewrite.Catalog(),
		"board":        board,
		"plan":         rewrite.Plan(board),
		"agents":       s.rewriteAgents(),
		"defaultAgent": s.resolveSkillTool("").ID,
	})
}

type rewriteAddRequest struct {
	Column string `json:"column"`
	Target string `json:"target"`
	Note   string `json:"note"`
}

// handleRewriteAdd places an offered target on the board. It refuses a target
// ctxforge does not offer, so the UI cannot add a downgrade.
func (s *Server) handleRewriteAdd(w http.ResponseWriter, r *http.Request) {
	var body rewriteAddRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid card"))
		return
	}
	column := body.Column
	if column == "" {
		column = rewrite.ColumnProposed
	}
	facts, err := extract.Extract(s.root, extract.Options{MaxFiles: 20000})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	board, err := rewrite.AddCard(s.root, facts, column, body.Target, body.Note)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.record("rewrite.add", "add target", "done", body.Target, "column="+column)
	writeJSON(w, http.StatusOK, map[string]any{"board": board, "plan": rewrite.Plan(board)})
}

type rewriteMoveRequest struct {
	Column string `json:"column"`
}

// handleRewriteMove moves a card between columns.
func (s *Server) handleRewriteMove(w http.ResponseWriter, r *http.Request) {
	target := r.PathValue("target")
	var body rewriteMoveRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid move"))
		return
	}
	board, err := rewrite.MoveCard(s.root, target, body.Column)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.record("rewrite.move", "move target", "done", target, "column="+body.Column)
	writeJSON(w, http.StatusOK, map[string]any{"board": board, "plan": rewrite.Plan(board)})
}

type rewriteHandoffRequest struct {
	Agent string `json:"agent"`
}

// handleRewriteHandoff assigns a card to an AI agent: it scaffolds the fresh
// project folder the agent builds into and records the queued work. The source
// project is never edited — the recreation is created in a new folder only.
func (s *Server) handleRewriteHandoff(w http.ResponseWriter, r *http.Request) {
	target := r.PathValue("target")
	var body rewriteHandoffRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid handoff"))
		return
	}
	agent := strings.TrimSpace(body.Agent)
	if agent == "" {
		agent = s.resolveSkillTool("").ID
	}
	facts, err := extract.Extract(s.root, extract.Options{MaxFiles: 20000})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	board, sc, err := rewrite.Handoff(s.root, facts, target, agent)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.record("rewrite.handoff", "hand off to AI", "done", target, "agent="+agent+" state="+rewrite.StateQueued+" out="+sc.Rel)
	writeJSON(w, http.StatusOK, map[string]any{"board": board, "plan": rewrite.Plan(board), "scaffold": sc})
}

type rewriteStateRequest struct {
	State string `json:"state"`
}

// handleRewriteState advances the AI-work state of a handed-off card as the
// agent starts (running) and finishes (done).
func (s *Server) handleRewriteState(w http.ResponseWriter, r *http.Request) {
	target := r.PathValue("target")
	var body rewriteStateRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid state"))
		return
	}
	board, err := rewrite.SetState(s.root, target, body.State)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.record("rewrite.state", "set AI work state", "done", target, "state="+body.State)
	writeJSON(w, http.StatusOK, map[string]any{"board": board, "plan": rewrite.Plan(board)})
}

// handleRewriteRemove takes a card off the board.
func (s *Server) handleRewriteRemove(w http.ResponseWriter, r *http.Request) {
	target := r.PathValue("target")
	board, err := rewrite.RemoveCard(s.root, target)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.record("rewrite.remove", "remove target", "done", target, "")
	writeJSON(w, http.StatusOK, map[string]any{"board": board, "plan": rewrite.Plan(board)})
}
