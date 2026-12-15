package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/tsiract/ctxforge/internal/extract"
	"github.com/tsiract/ctxforge/internal/inventory"
	"github.com/tsiract/ctxforge/internal/registry"
	"github.com/tsiract/ctxforge/internal/rewrite"
)

// The tooling UI mirrors the CLI for migrations too. A ticket moves Evaluate ->
// Todo when the user hands it to the AI queue; the scheduler picks a Todo ticket
// up and drives it through analysis, implement, verification and e2e to Done. The
// UI records the user's moves and a reopen (Done -> In Progress) that must carry
// a reason. ctxforge rewrites no code and can never place a downgrade:
// rewrite.AddCard enforces the upgrade rule for curated targets.

// rewriteAgent is one AI tool a ticket can be handed to.
type rewriteAgent struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Present bool   `json:"present"` // the tool's project directory exists
}

// rewriteAgents lists the AI tools a ticket can be handed to, marking the ones
// already present in the project so the UI can default sensibly.
func (s *Server) rewriteAgents() []rewriteAgent {
	out := make([]rewriteAgent, 0)
	for _, t := range registry.All() {
		out = append(out, rewriteAgent{ID: t.ID, Label: t.DisplayName, Present: dirExists(filepath.Join(s.root, t.ProjectDirectory))})
	}
	return out
}

// rewriteWayTool returns the registry tool a rewrite ticket runs with: the
// agent way mapped to "rewrite", else the legacy rewriteAgent setting, else the
// tool already present in the project. A rewrite needs an agent, so a mapped
// Local LLM way is ignored rather than faked.
func (s *Server) rewriteWayTool() string {
	if w, ok := s.wayFor("rewrite"); ok {
		if tool, ok := w.wayTool(); ok {
			return tool
		}
	}
	return s.setting("rewriteAgent", s.resolveSkillTool("").ID)
}

// handleRewriteGet returns everything the board view needs at once: the
// suggestion from the project's facts, the curated catalog, the board, the
// derived plan, the AI agents and whether creating a ticket would alter an
// unfinished plan.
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
	inv, err := inventory.Load(s.root)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"suggestion":    rewrite.Suggest(facts),
		"catalog":       rewrite.Catalog(),
		"board":         board,
		"plan":          rewrite.Plan(board),
		"agents":        s.rewriteAgents(),
		"defaultAgent":  s.rewriteWayTool(),
		"ticketWarning": rewrite.TicketWarning(board),
		"inventory":     inv.Entries,
		"columns":       []string{rewrite.ColumnEvaluate, rewrite.ColumnTodo, rewrite.ColumnDoing, rewrite.ColumnDone},
	})
}

type rewriteAddRequest struct {
	Target string `json:"target"`
	Note   string `json:"note"`
}

// handleRewriteAdd places an offered target on the board in Evaluate. It refuses
// a target ctxforge does not offer, so the UI cannot add a downgrade.
func (s *Server) handleRewriteAdd(w http.ResponseWriter, r *http.Request) {
	var body rewriteAddRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid card"))
		return
	}
	facts, err := extract.Extract(s.root, extract.Options{MaxFiles: 20000})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	board, err := rewrite.AddCard(s.root, facts, body.Target, body.Note)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.record("rewrite.add", "add target", "done", body.Target, "column="+rewrite.ColumnEvaluate)
	writeJSON(w, http.StatusOK, map[string]any{"board": board, "plan": rewrite.Plan(board)})
}

type rewriteTicketRequest struct {
	Title string `json:"title"`
	Area  string `json:"area"`
	Note  string `json:"note"`
}

// handleRewriteTicket creates a user ticket in Evaluate. A ticket names work of
// its own, so the UI warns that it can alter the original rewriting plan.
func (s *Server) handleRewriteTicket(w http.ResponseWriter, r *http.Request) {
	var body rewriteTicketRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid ticket"))
		return
	}
	board, id, err := rewrite.AddTicket(s.root, body.Title, body.Area, body.Note)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.record("rewrite.ticket", "create ticket", "done", id, "area="+body.Area)
	writeJSON(w, http.StatusOK, map[string]any{"board": board, "plan": rewrite.Plan(board), "id": id})
}

type rewriteMoveRequest struct {
	Column string `json:"column"`
}

// handleRewriteMove moves a ticket from Evaluate to Todo. Every other move is
// refused; the AI drives the rest and a Done ticket is reopened explicitly.
func (s *Server) handleRewriteMove(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body rewriteMoveRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid move"))
		return
	}
	board, err := rewrite.MoveCard(s.root, id, body.Column)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.record("rewrite.move", "move ticket", "done", id, "column="+body.Column)
	writeJSON(w, http.StatusOK, map[string]any{"board": board, "plan": rewrite.Plan(board)})
}

// reclaim limits keep a reopen request bounded: a comment and a handful of small
// images. Anything larger is rejected so the board file stays small.
const (
	maxReopenImages = 8
	maxImageBytes   = 5 << 20 // 5 MiB per image
)

type rewriteImage struct {
	Name string `json:"name"`
	Data string `json:"data"` // base64, optionally a data: URL
}

type rewriteReopenRequest struct {
	Comment string         `json:"comment"`
	Images  []rewriteImage `json:"images"`
}

// handleRewriteReopen moves a Done ticket back to In Progress. The comment is
// required; images are optional.
func (s *Server) handleRewriteReopen(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body rewriteReopenRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<26)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid reopen"))
		return
	}
	if strings.TrimSpace(body.Comment) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("a reopen needs a comment explaining the problem"))
		return
	}
	if len(body.Images) > maxReopenImages {
		writeErr(w, http.StatusBadRequest, errors.New("too many images"))
		return
	}
	images := make([]rewrite.Attachment, 0, len(body.Images))
	for _, img := range body.Images {
		data, err := decodeImage(img.Data)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if len(data) == 0 {
			continue
		}
		if len(data) > maxImageBytes {
			writeErr(w, http.StatusBadRequest, errors.New("image is too large"))
			return
		}
		images = append(images, rewrite.Attachment{Name: img.Name, Data: data})
	}
	board, err := rewrite.ReopenCard(s.root, id, body.Comment, images)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.record("rewrite.reopen", "reopen ticket", "done", id, "images="+strconv.Itoa(len(images)))
	writeJSON(w, http.StatusOK, map[string]any{"board": board, "plan": rewrite.Plan(board)})
}

// handleRewriteRemove takes a ticket off the board.
func (s *Server) handleRewriteRemove(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	board, err := rewrite.RemoveCard(s.root, id)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.record("rewrite.remove", "remove ticket", "done", id, "")
	writeJSON(w, http.StatusOK, map[string]any{"board": board, "plan": rewrite.Plan(board)})
}

// decodeImage accepts base64 image data, with or without a data: URL prefix.
func decodeImage(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if i := strings.Index(raw, ","); strings.HasPrefix(raw, "data:") && i >= 0 {
		raw = raw[i+1:]
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, errors.New("image is not valid base64")
	}
	return data, nil
}

// ---- scheduler ----

// runRewriteScheduler picks up the tickets a user moved to Todo and drives them
// through the pipeline. It shares the server context, so it stops when the dev
// server does. It is the deterministic half of the AI workflow: analysis,
// implement and verification always run, and e2e (with screenshots) runs only
// for a front-end ticket.
func (s *Server) runRewriteScheduler(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.pickUpTickets()
		}
	}
}

// pickUpTickets advances every Todo ticket once and records one audit event per
// ticket, so the board and the ledger never disagree.
func (s *Server) pickUpTickets() {
	board, err := rewrite.Load(s.root)
	if err != nil {
		return
	}
	ids := rewrite.TodoIDs(board)
	if len(ids) == 0 {
		return
	}
	facts, err := extract.Extract(s.root, extract.Options{MaxFiles: 20000})
	if err != nil {
		return
	}
	agent := s.rewriteWayTool()
	for _, id := range ids {
		res, err := rewrite.RunTicket(s.root, facts, id, agent)
		if err != nil {
			s.recordResult("rewrite.pipeline", "advance ticket", "error", id, "", err.Error())
			continue
		}
		detail := "stages=" + strings.Join(res.Stages, " > ")
		if res.E2E {
			detail += "; e2e screenshots=" + strings.Join(res.Screenshots, ", ")
		}
		s.recordResult("rewrite.pipeline", "advance ticket", "done", id, detail, res.OutDir)
	}
}
