package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/tsiract/ctxforge/internal/integrations"
)

// The Integrations page is a catalog of n8n marketplace integrations. ctxforge
// implements no connector of its own: n8n owns the connector, its credentials
// and its triggers, so ctxforge only records which node the user enabled and
// the parameters its node needs. The workflow id is derived from the node and
// the n8n base URL is shared (set once in Settings), so neither is asked for.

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
		"n8nUrl":    s.n8nURL(),
	})
}

type n8nAddRequest struct {
	Node    string            `json:"node"`
	Enabled bool              `json:"enabled"`
	Params  map[string]string `json:"params"`
	Note    string            `json:"note"`
}

// handleN8nAdd enables or updates one integration with its parameters. There is
// one configuration per node, so posting a node that already exists updates it.
func (s *Server) handleN8nAdd(w http.ResponseWriter, r *http.Request) {
	var body n8nAddRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid integration payload"))
		return
	}
	reg, err := integrations.AddInstance(s.root, integrations.Instance{
		Node:    body.Node,
		Enabled: body.Enabled,
		Params:  body.Params,
		Note:    body.Note,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	status := "disabled"
	if body.Enabled {
		status = "enabled"
	}
	s.record("integration.n8n.add", "save n8n integration", "done", strings.TrimSpace(body.Node), status)
	writeJSON(w, http.StatusOK, map[string]any{"instances": reg.Instances})
}

type n8nToggleRequest struct {
	Enabled bool `json:"enabled"`
}

// handleN8nToggle flips the enabled flag of a configured node while keeping its
// parameters, so a service can be turned off and back on without re-entering
// its credentials.
func (s *Server) handleN8nToggle(w http.ResponseWriter, r *http.Request) {
	// The instance id is the node id (one configuration per node).
	id := r.PathValue("id")
	var body n8nToggleRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid toggle payload"))
		return
	}
	reg, err := integrations.SetEnabled(s.root, id, body.Enabled)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	action := "disable n8n integration"
	if body.Enabled {
		action = "enable n8n integration"
	}
	s.record("integration.n8n.add", action, "done", id, "")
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
