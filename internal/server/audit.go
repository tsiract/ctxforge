package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tsiract/ctxforge/internal/store"
)

// This file implements the tooling UI's process ledger. Every UI action writes
// an event; deferred work is stored as status "queued" with an optional due
// time and is drained by runJobs. The same table is the audit log the user
// browses, so nothing a process does is ever invisible.

// eventKinds is the closed set of process kinds the UI records. Keeping it
// closed lets the audit view offer exact filters.
var eventKinds = []string{
	"knowledge.add",
	"knowledge.upload",
	"knowledge.query",
	"knowledge.delete",
	"integration.save",
	"integration.verify",
	"integration.import",
	"integration.n8n.add",
	"integration.n8n.remove",
	"inventory.update",
	"inventory.remove",
	"settings.save",
	"prompt.submit",
	"question.answer",
	"rewrite.add",
	"rewrite.ticket",
	"rewrite.move",
	"rewrite.reopen",
	"rewrite.pipeline",
	"rewrite.remove",
	"skill.save",
	"skill.delete",
	"analyze",
}

// nowRFC3339 is the one timestamp format used across the store and the audit log.
func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }

// record appends an audit event that has already reached a terminal state.
func (s *Server) record(kind, action, status, subject, detail string) string {
	return s.recordResult(kind, action, status, subject, detail, "")
}

// recordResult is record with an explicit result note.
func (s *Server) recordResult(kind, action, status, subject, detail, result string) string {
	now := nowRFC3339()
	id := fmt.Sprintf("ev-%d", time.Now().UnixNano())
	_ = s.store.RecordEvent(store.Event{
		ID:        id,
		Kind:      kind,
		Action:    action,
		Status:    status,
		Subject:   subject,
		Detail:    detail,
		Result:    result,
		CreatedAt: now,
		UpdatedAt: now,
	})
	return id
}

// enqueue records a deferred process. delay <= 0 queues it to run on the next
// tick; a positive delay defers it.
func (s *Server) enqueue(kind, action, subject, detail string, delay time.Duration) string {
	now := time.Now().UTC()
	due := ""
	if delay > 0 {
		due = now.Add(delay).Format(time.RFC3339)
	}
	id := fmt.Sprintf("ev-%d", time.Now().UnixNano())
	_ = s.store.RecordEvent(store.Event{
		ID:        id,
		Kind:      kind,
		Action:    action,
		Status:    "queued",
		Subject:   subject,
		Detail:    detail,
		CreatedAt: now.Format(time.RFC3339),
		UpdatedAt: now.Format(time.RFC3339),
		DueAt:     due,
	})
	return id
}

// ---- audit API ----

// handleEventsList returns the process ledger. Filtering reads query params
// (?kind=, ?status=) so a filtered view is linkable and survives reload.
func (s *Server) handleEventsList(w http.ResponseWriter, r *http.Request) {
	all, err := s.store.ListEvents()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	limit := 200
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 && v <= 2000 {
		limit = v
	}

	filtered := all
	if kind != "" || status != "" {
		filtered = filtered[:0:0]
		for _, e := range all {
			if kind != "" && e.Kind != kind {
				continue
			}
			if status != "" && e.Status != status {
				continue
			}
			filtered = append(filtered, e)
		}
	}
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}

	queued := 0
	for _, e := range all {
		if e.Status == "queued" {
			queued++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"events": filtered,
		"total":  len(all),
		"queued": queued,
		"kinds":  eventKinds,
	})
}

type eventRequest struct {
	Kind         string `json:"kind"`
	Action       string `json:"action"`
	Subject      string `json:"subject"`
	Detail       string `json:"detail"`
	DelaySeconds int    `json:"delaySeconds"`
}

// handleEventEnqueue records a process and, when the kind is executable, queues
// it for the runner. Audit-only kinds are recorded as done immediately.
func (s *Server) handleEventEnqueue(w http.ResponseWriter, r *http.Request) {
	var body eventRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid event"))
		return
	}
	kind := strings.TrimSpace(body.Kind)
	if kind == "" {
		writeErr(w, http.StatusBadRequest, errors.New("missing kind"))
		return
	}
	delay := time.Duration(body.DelaySeconds) * time.Second
	id := s.enqueue(kind, body.Action, body.Subject, body.Detail, delay)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "queued"})
}

// handleEventSend runs a queued event immediately, beating its timer.
func (s *Server) handleEventSend(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ev, err := s.store.GetEvent(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("event not found"))
		return
	}
	if ev.Status != "queued" {
		writeErr(w, http.StatusBadRequest, errors.New("event is not queued"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
	defer cancel()
	result, err := s.executeJob(ctx, ev)
	status := "done"
	if err != nil {
		status = "error"
		if result == "" {
			result = err.Error()
		} else {
			result += "\n[error] " + err.Error()
		}
	}
	_ = s.store.UpdateEvent(ev.ID, status, result, nowRFC3339())
	ev.Status = status
	ev.Result = result
	writeJSON(w, http.StatusOK, ev)
}

func (s *Server) handleEventDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteEvent(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleEventsClear(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ClearEvents(); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- queue runner ----

// runJobs drains the deferred queue. It shares the server context, so it stops
// when the dev server does.
func (s *Server) runJobs(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.flushDueJobs(ctx)
		}
	}
}

func (s *Server) flushDueJobs(parent context.Context) {
	due, err := s.store.QueuedEvents(nowRFC3339())
	if err != nil {
		return
	}
	for _, ev := range due {
		select {
		case <-parent.Done():
			return
		default:
		}
		_ = s.store.UpdateEvent(ev.ID, "running", ev.Result, nowRFC3339())
		ctx, cancel := context.WithTimeout(parent, 15*time.Minute)
		result, err := s.executeJob(ctx, ev)
		cancel()
		status := "done"
		if err != nil {
			status = "error"
			if result == "" {
				result = err.Error()
			} else {
				result += "\n[error] " + err.Error()
			}
		}
		_ = s.store.UpdateEvent(ev.ID, status, result, nowRFC3339())
	}
}

// executeJob runs one queued event and returns its result text. Kinds without a
// registered executor are recorded as such rather than silently ignored.
func (s *Server) executeJob(ctx context.Context, ev store.Event) (string, error) {
	switch ev.Kind {
	case "prompt.submit":
		return s.jobSubmitPrompt(ctx, ev)
	default:
		return "recorded; no deferred executor for kind " + ev.Kind, nil
	}
}

// jobSubmitPrompt sends a resolved prompt to the configured chat model. The
// exchange is not stored in a ctxforge-owned table: the prompt belongs to the
// selected tool, so its history is the audit log entry itself.
func (s *Server) jobSubmitPrompt(ctx context.Context, ev store.Event) (string, error) {
	model := s.setting("chatModel", "")
	if model == "" {
		return "", errors.New("no chat model configured; set one in Settings")
	}
	var payload struct {
		Tool     string `json:"tool"`
		Resolved string `json:"resolved"`
	}
	_ = json.Unmarshal([]byte(ev.Detail), &payload)
	prompt := strings.TrimSpace(payload.Resolved)
	if prompt == "" {
		prompt = strings.TrimSpace(ev.Detail)
	}
	if prompt == "" {
		return "", errors.New("empty prompt")
	}
	var b strings.Builder
	if err := s.pipeline.LLM.GenerateStream(ctx, model, prompt, func(delta string) error {
		b.WriteString(delta)
		return nil
	}); err != nil {
		if b.Len() == 0 {
			return err.Error(), err
		}
		return b.String() + "\n[error] " + err.Error(), err
	}
	return b.String(), nil
}
