package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/tsiract/ctxforge/internal/integrations"
)

// The Integrations page is an add-driven catalog of n8n marketplace
// integrations. ctxforge implements no connector of its own: n8n owns the
// connector, its credentials and its triggers, so ctxforge only records which
// node the user wired up, the workflow id it lives in and the parameters they
// set. The registry is a project file, so the CLI and the UI share one source
// of truth.

func (s *Server) handleN8nGet(w http.ResponseWriter, r *http.Request) {
	reg, err := integrations.LoadRegistry(s.root)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"catalog":   integrations.Catalog(),
		"instances": reg.Instances,
		"directory": integrations.Dir(s.root),
	})
}

type n8nAddRequest struct {
	ID         string            `json:"id"`
	Node       string            `json:"node"`
	WorkflowID string            `json:"workflowId"`
	BaseURL    string            `json:"baseUrl"`
	Params     map[string]string `json:"params"`
	Note       string            `json:"note"`
}

// handleN8nAdd adds or updates one configured integration. A blank id adds a new
// instance; a set id edits the existing one in place.
func (s *Server) handleN8nAdd(w http.ResponseWriter, r *http.Request) {
	var body n8nAddRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid integration payload"))
		return
	}
	reg, err := integrations.AddInstance(s.root, integrations.Instance{
		ID:         body.ID,
		Node:       body.Node,
		WorkflowID: body.WorkflowID,
		BaseURL:    body.BaseURL,
		Params:     body.Params,
		Note:       body.Note,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	action := "add n8n integration"
	if strings.TrimSpace(body.ID) != "" {
		action = "update n8n integration"
	}
	s.record("integration.n8n.add", action, "done", strings.TrimSpace(body.Node), strings.TrimSpace(body.WorkflowID))
	writeJSON(w, http.StatusOK, map[string]any{"instances": reg.Instances})
}

// handleN8nRemove deletes one configured integration.
func (s *Server) handleN8nRemove(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	reg, err := integrations.RemoveInstance(s.root, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	s.record("integration.n8n.remove", "remove n8n integration", "done", id, "")
	writeJSON(w, http.StatusOK, map[string]any{"instances": reg.Instances})
}
