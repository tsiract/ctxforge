package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tsiract/ctxforge/internal/registry"
	"github.com/tsiract/ctxforge/internal/store"
)

// This file makes the prompt studio tool-aware. A prompt is not one static
// string: it adapts to the CLI/IDE the user selected (its idiom, its
// instruction file, its slash commands) and lets the user switch which of that
// tool's activated capabilities appear in the prompt. Templates and feature
// snippets live here so dev, serve and mcp stay consistent.

// promptTool is one selectable AI tool in the prompt studio.
type promptTool struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Hint    string `json:"hint"`
	CLI     string `json:"cli"`
	Install string `json:"install"`
}

// promptFeature is one togglable capability of the selected tool. Supported is
// derived from the registry's documented capability text, never invented.
type promptFeature struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Detail    string `json:"detail"`
	Snippet   string `json:"snippet"`
	Supported bool   `json:"supported"`
}

var featureLabels = []struct{ id, label string }{
	{"skills", "Skills"},
	{"instructions", "Instructions file"},
	{"commands", "Commands"},
	{"agents", "Subagents"},
	{"hooks", "Hooks"},
}

// promptTools lists every documented target for the tool selector.
func promptTools() []promptTool {
	out := []promptTool{}
	for _, t := range registry.All() {
		out = append(out, promptTool{ID: t.ID, Label: t.DisplayName, Hint: toolHint(t), CLI: t.CLI, Install: t.Install})
	}
	return out
}

func toolHint(t registry.Target) string {
	if t.CLI != "" {
		return "Launch with `" + t.CLI + "`, then paste this prompt."
	}
	return "Open the project in " + t.DisplayName + " and use its chat."
}

// toolFeatures returns the selected tool's documented capabilities as toggles.
func toolFeatures(t registry.Target) []promptFeature {
	out := []promptFeature{}
	for _, f := range featureLabels {
		detail := t.Capabilities[f.id]
		out = append(out, promptFeature{
			ID:        f.id,
			Label:     f.label,
			Detail:    detail,
			Snippet:   featureSnippet(t, f.id),
			Supported: capabilitySupported(detail),
		})
	}
	return out
}

// capabilitySupported treats "not installed", "not implemented" and "unverified"
// capability notes as unsupported.
func capabilitySupported(detail string) bool {
	d := strings.ToLower(detail)
	if d == "" {
		return false
	}
	for _, negative := range []string{"not installed", "not implemented", "unverified"} {
		if strings.Contains(d, negative) {
			return false
		}
	}
	return true
}

// instructionsFile returns the tool's project instruction file name.
func instructionsFile(t registry.Target) string {
	switch t.ID {
	case "claude":
		return "CLAUDE.md"
	case "codex", "opencode", "factory", "amp", "antigravity", "zed", "crush", "qwen":
		return "AGENTS.md"
	case "gemini":
		return "GEMINI.md"
	case "copilot":
		return ".github/copilot-instructions.md"
	case "cursor":
		return ".cursor/rules"
	case "trae":
		return ".trae/rules"
	case "kiro":
		return ".kiro/steering"
	default:
		return "AGENTS.md"
	}
}

// featureSnippet renders how to invoke one capability in the tool's own idiom.
func featureSnippet(t registry.Target, key string) string {
	switch key {
	case "skills":
		return "- Load the `ctxforge-analyze` skill before you begin."
	case "instructions":
		return "- Follow the project instructions in `" + instructionsFile(t) + "`."
	case "commands":
		switch t.ID {
		case "claude":
			return "- You may drive this with slash commands; `/ctxforge-analyze` starts the investigation."
		case "copilot":
			return "- Prefer the repository prompt file `.github/prompts/ctxforge-analyze.prompt.md`."
		default:
			return "- Invoke the skill from your command palette where the tool exposes one."
		}
	case "agents":
		return "- Delegate long searches to a subagent and keep the main thread on synthesis."
	case "hooks":
		return "- Respect any configured hooks; do not bypass permissions."
	}
	return ""
}

// defaultPromptFor returns the tool-idiomatic default template.
func defaultPromptFor(toolID string) string {
	lead := "You are an AI coding assistant working in this repository."
	if t, ok := registry.Find(toolID); ok {
		switch t.ID {
		case "claude":
			lead = "You are Claude Code working in this repository. You may use slash commands, subagents and prompt caching."
		case "codex":
			lead = "You are OpenAI Codex working in this repository."
		case "copilot":
			lead = "You are GitHub Copilot working in this repository. Start from the repository prompt file, then investigate."
		case "gemini":
			lead = "You are Gemini CLI working in this repository."
		default:
			if t.DisplayName != "" {
				lead = "You are working in this repository with " + t.DisplayName + "."
			}
		}
	}
	// One idea per line, joined by single newlines. A prompt is pasted into a
	// terminal, so blank lines are noise the user would have to trim — the
	// template carries none. Each line does one job: set the role, name the
	// procedure, scope the investigation, list the enabled tooling, name the
	// evidence rule, name the deliverable, then the user's own instruction.
	lines := []string{
		lead,
		"Load the ctxforge-analyze skill, then reverse-engineer this project into evidence-backed, technology-neutral specifications another team could rebuild from without the original code.",
		`Investigate the project "{{project}}" (inferred purpose: {{purpose}}). Focus the investigation on: {{scope}}.`,
		"{{tools}}",
		"Start from deterministic facts: run `ctxforge extract`, then use `ctxforge search` and `ctxforge pack` to find and read the relevant files.",
		"For every material claim, cite the file and line it came from; label anything you cannot verify as unknown, and never invent evidence.",
		"Record each gap, contradiction or unresolved decision as a question under `.ai-context/questions/`, and write the reconstruction documents under `.ai-context/reconstruction/`.",
		"{{extra}}",
	}
	return strings.Join(lines, "\n")
}

// promptBrief is one selectable analysis pre-text — a short, focused brief that
// seeds the investigation. The briefs mirror the reconstruction areas, so
// picking one narrows the scope instead of the user writing the prompt afresh.
type promptBrief struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Text  string `json:"text"`
}

// promptBriefs returns the selectable analysis pre-texts, in default-first
// order. Each Text is written to slot straight after "Focus the investigation
// on: " in the template, so it reads as a scope the user narrowed rather than a
// second sentence competing with the prompt.
func promptBriefs() []promptBrief {
	return []promptBrief{
		{
			ID:    "full",
			Label: "Full reverse-engineering",
			Text:  "the complete reconstruction set — purpose and capabilities, the data model, the interfaces, security and operations, and how the parts wire together.",
		},
		{
			ID:    "data",
			Label: "Data model",
			Text:  "the data model: the entities, schemas, storage and migrations, and every flow that reads or writes data.",
		},
		{
			ID:    "interfaces",
			Label: "Interfaces & APIs",
			Text:  "the interfaces: the HTTP/API surface, the CLI commands, events and messages, and the contracts between them.",
		},
		{
			ID:    "security",
			Label: "Security",
			Text:  "security: authentication, authorization, secrets handling, input validation, and the trust boundaries between components.",
		},
		{
			ID:    "operations",
			Label: "Operations & deployment",
			Text:  "operations: build and packaging, configuration, deployment, runtime dependencies, and observability.",
		},
		{
			ID:    "questions",
			Label: "Open questions",
			Text:  "what is unresolved: the contradictions, gaps and unknowns in the extracted facts, each raised as a question the user can answer.",
		},
	}
}

// handlePromptGet returns the tool-aware template and its feature catalog. The
// prompt is generated from the selected tool's own conventions (instructions
// file, slash commands, capabilities); ctxforge stores no prompt of its own.
func (s *Server) handlePromptGet(w http.ResponseWriter, r *http.Request) {
	t, ok := registry.Find(strings.TrimSpace(r.URL.Query().Get("tool")))
	if !ok {
		t, _ = registry.Find("claude")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tool":     t.ID,
		"label":    t.DisplayName,
		"cli":      t.CLI,
		"template": defaultPromptFor(t.ID),
		"tools":    promptTools(),
		"features": toolFeatures(t),
		"briefs":   promptBriefs(),
	})
}

type promptSubmitRequest struct {
	Tool         string `json:"tool"`
	Resolved     string `json:"resolved"`
	Queue        bool   `json:"queue"`
	DelaySeconds int    `json:"delaySeconds"`
}

// handlePromptPost queues a resolved prompt for the deferred submission. It is
// not persisted as a ctxforge artifact: it becomes an audited process event,
// which is also the prompt's history.
func (s *Server) handlePromptPost(w http.ResponseWriter, r *http.Request) {
	var body promptSubmitRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid prompt"))
		return
	}
	tool := strings.TrimSpace(body.Tool)
	if tool == "" {
		tool = "claude"
	}
	if _, ok := registry.Find(tool); !ok {
		writeErr(w, http.StatusBadRequest, errors.New("unknown tool"))
		return
	}
	prompt := strings.TrimSpace(body.Resolved)
	if prompt == "" {
		writeErr(w, http.StatusBadRequest, errors.New("empty prompt"))
		return
	}
	detail, _ := json.Marshal(map[string]string{"tool": tool, "resolved": prompt})
	var delay time.Duration
	if body.Queue {
		delay = time.Duration(body.DelaySeconds) * time.Second
	}
	id := s.enqueue("prompt.submit", "submit prompt for "+tool, tool, string(detail), delay)
	writeJSON(w, http.StatusOK, map[string]any{"eventId": id, "status": "queued"})
}

// handlePromptHistory returns the prompt processes from the audit log, newest
// first. The prompt has a history without ctxforge owning a prompt store.
func (s *Server) handlePromptHistory(w http.ResponseWriter, r *http.Request) {
	all, err := s.store.ListEvents()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	history := []store.Event{}
	for _, e := range all {
		if e.Kind == "prompt.submit" {
			history = append(history, e)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": history})
}

// handlePromptHistoryDelete removes one prompt process from the audit log.
func (s *Server) handlePromptHistoryDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteEvent(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
