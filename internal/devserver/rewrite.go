package devserver

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/tsiract/ctxforge/internal/extract"
	"github.com/tsiract/ctxforge/internal/rewrite"
)

// The tooling UI mirrors the CLI for migrations too. The board is a Kanban of
// curated targets; the UI shows what ctxforge offers (upgrades only) and records
// the user's planning moves. It rewrites no code and can never place a
// downgrade: rewrite.AddCard enforces the upgrade rule.

// handleRewriteGet returns everything the board view needs at once: the
// suggestion from the project's facts, the curated catalog, the board and the
// derived plan.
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
		"suggestion": rewrite.Suggest(facts),
		"catalog":    rewrite.Catalog(),
		"board":      board,
		"plan":       rewrite.Plan(board),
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
