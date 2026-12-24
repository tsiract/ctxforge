package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/tsiract/ctxforge/internal/inventory"
)

// The Inventory page records the third-party services a project depends on and
// how each is meant to be replaced. Like the n8n registry it is a project file,
// so the CLI and the UI share one source of truth and every mutation writes an
// audit event.

func (s *Server) handleInventoryGet(w http.ResponseWriter, r *http.Request) {
	reg, err := inventory.Load(s.root)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"entries":   reg.Entries,
		"directory": inventory.Dir(s.root),
	})
}

type inventoryUpsertRequest struct {
	ID             string `json:"id"`
	Service        string `json:"service"`
	Responsibility string `json:"responsibility"`
	Source         string `json:"source"`
	Note           string `json:"note"`
	Replacement    string `json:"replacement"`
}

// handleInventoryUpsert adds or edits one service. A blank id adds a new entry;
// a set id edits the existing one in place.
func (s *Server) handleInventoryUpsert(w http.ResponseWriter, r *http.Request) {
	var body inventoryUpsertRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid inventory payload"))
		return
	}
	f, err := inventory.Upsert(s.root, inventory.Entry{
		ID:             body.ID,
		Service:        body.Service,
		Responsibility: body.Responsibility,
		Source:         body.Source,
		Note:           body.Note,
		Replacement:    body.Replacement,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// Recover the saved entry's id: Upsert trims fields and derives a blank id
	// from the service name.
	id := strings.TrimSpace(body.ID)
	if id == "" {
		id = inventory.Slug(strings.TrimSpace(body.Service))
	}
	entry := inventory.Entry{ID: id}
	for _, e := range f.Entries {
		if e.ID == id {
			entry = e
			break
		}
	}
	s.record("inventory.update", "upsert inventory entry", "done", entry.ID, entry.Service)
	writeJSON(w, http.StatusOK, map[string]any{"entries": f.Entries})
}

// handleInventoryRemove deletes one recorded service.
func (s *Server) handleInventoryRemove(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	f, err := inventory.Remove(s.root, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	s.record("inventory.remove", "remove inventory entry", "done", id, "")
	writeJSON(w, http.StatusOK, map[string]any{"entries": f.Entries})
}
