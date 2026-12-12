package devserver

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/tsiract/ctxforge/internal/questions"
)

// The tooling UI mirrors the CLI: it never authors a question (the analysis
// does, by writing .ai-context/questions/) and it never invents an answer. It
// lists what the investigation raised and records the user's reply, so the CLI,
// the UI and the agent all share one source of truth.

func (s *Server) handleQuestionsList(w http.ResponseWriter, r *http.Request) {
	qs, err := questions.List(s.root)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	open := 0
	for _, q := range qs {
		if q.Status == "open" || q.Status == "deferred" || q.Status == "unknown" {
			open++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"questions": qs,
		"open":      open,
		"dir":       filepath.ToSlash(questions.Dir(s.root)),
	})
}

func (s *Server) handleQuestionGet(w http.ResponseWriter, r *http.Request) {
	q, err := questions.Get(s.root, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("question not found"))
		return
	}
	writeJSON(w, http.StatusOK, q)
}

type answerRequest struct {
	Answer     string `json:"answer"`
	Respondent string `json:"respondent"`
	Status     string `json:"status"`
}

// handleQuestionAnswer is the only write the UI performs here: the user's reply
// to a question the analysis raised.
func (s *Server) handleQuestionAnswer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body answerRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid answer"))
		return
	}
	if strings.TrimSpace(body.Answer) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("answer text is required"))
		return
	}
	q, err := questions.Answer(s.root, id, body.Answer, body.Respondent, body.Status)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.record("question.answer", "answer question", "done", q.ID, "status="+q.Status)
	writeJSON(w, http.StatusOK, q)
}
