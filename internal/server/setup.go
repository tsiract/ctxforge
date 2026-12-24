package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/tsiract/ctxforge/internal/agent"
	"github.com/tsiract/ctxforge/internal/registry"
	"github.com/tsiract/ctxforge/internal/setup"
)

// The project-preparation endpoints back the dashboard banner that offers to run
// `ctxforge init` when the served project has not been initialized yet. The
// server drives the same internal/setup package the CLI uses, so a project set
// up from the UI and one set up from the terminal are identical.

// setupStatus is what the UI needs to decide whether to show the banner.
type setupStatus struct {
	Initialized bool   `json:"initialized"`
	Agent       string `json:"agent,omitempty"`
	SkillPath   string `json:"skillPath,omitempty"`
	Updated     string `json:"updated,omitempty"`
}

func (s *Server) setupView() setupStatus {
	rec, err := setup.Load(s.root)
	if err != nil {
		return setupStatus{Initialized: false}
	}
	return setupStatus{Initialized: true, Agent: rec.Agent, SkillPath: rec.SkillPath, Updated: rec.Updated}
}

// handleSetupGet reports whether the served project has been initialized.
func (s *Server) handleSetupGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.setupView())
}

// handleSetupPost runs the preparation steps — the UI equivalent of
// `ctxforge init`. An explicit {"agent"} chooses the tool; otherwise the server
// reuses the project's own tool directory or a detected AI CLI.
func (s *Server) handleSetupPost(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Agent string `json:"agent"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body)
	a, err := s.resolveSetupAgent(body.Agent)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if _, err := setup.Run(s.root, a, s.version); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.record("setup.init", "initialize project", "done", "setup", "agent="+a.Name)
	writeJSON(w, http.StatusOK, s.setupView())
}

// resolveSetupAgent picks the tool to initialize. An explicit, known name wins;
// otherwise the project's own tool directory, then an AI CLI found on PATH. It
// refuses rather than guess when nothing indicates a tool.
func (s *Server) resolveSetupAgent(name string) (agent.Adapter, error) {
	if name = strings.TrimSpace(name); name != "" {
		if a, ok := agent.Find(name); ok {
			return a, nil
		}
		return agent.Adapter{}, fmt.Errorf("unknown tool %q", name)
	}
	for _, t := range registry.All() {
		if dirExists(filepath.Join(s.root, t.ProjectDirectory)) {
			if a, ok := agent.Find(t.ID); ok {
				return a, nil
			}
		}
	}
	if avail := agent.Available(); len(avail) > 0 {
		return avail[0], nil
	}
	return agent.Adapter{}, errors.New("no AI tool detected in this project; run `ctxforge init` in a terminal to choose one")
}
