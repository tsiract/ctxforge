// Package prompt builds the tool-aware investigation prompt. The CLI and the
// tooling UI render the exact same text, so both stay 1:1.
package prompt

import (
	"fmt"
	"sort"
	"strings"

	"github.com/tsiract/ctxforge/internal/registry"
)

// Tool is the per-target prompt profile. It is derived from the registry and a
// small table of tool-specific wording, so every tool produces a different
// prompt.
type Tool struct {
	ID               string   `json:"id"`
	Label            string   `json:"label"`
	Vendor           string   `json:"vendor,omitempty"`
	CLI              string   `json:"cli,omitempty"`
	Lead             string   `json:"lead"`
	SkillsDir        string   `json:"skills_dir"`
	InstructionsFile string   `json:"instructions_file"`
	Command          string   `json:"command"`
	Agents           string   `json:"agents"`
	Hooks            string   `json:"hooks"`
	Features         []string `json:"features"`
}

type spec struct {
	lead             string
	instructionsFile string
	command          string
	agents           string
	hooks            string
	features         []string
}

// specByID holds the wording that genuinely differs between tools. Anything not
// listed falls back to a registry-derived generic profile.
var specByID = map[string]spec{
	"claude": {
		lead:             "You are Claude Code working in this repository. You may use slash commands, subagents and prompt caching.",
		instructionsFile: "CLAUDE.md",
		command:          "Skills are invoked as slash commands, for example /ctxforge-analyze.",
		agents:           "Delegate long searches to a subagent with the Task tool.",
		hooks:            "Respect any configured hooks before running a command.",
		features:         []string{"skills", "slash commands", "subagents", "prompt caching", "hooks"},
	},
	"codex": {
		lead:             "You are OpenAI Codex working in this repository.",
		instructionsFile: "AGENTS.md",
		command:          "Invoke the skill from the Codex skill picker; there are no slash commands.",
		agents:           "Agent configuration is documented; run one task at a time.",
		hooks:            "Hooks are unverified for this integration; do not assume them.",
		features:         []string{"skills", "AGENTS.md", "agent configuration"},
	},
	"copilot": {
		lead:             "You are GitHub Copilot working in this repository. Start from the repository prompt file, then investigate.",
		instructionsFile: ".github/copilot-instructions.md",
		command:          "Prefer the repository prompt file .github/prompts/ctxforge-analyze.prompt.md.",
		agents:           "Custom agents are documented; not installed.",
		hooks:            "Hooks are unverified for this integration.",
		features:         []string{"skills", "repository instructions", "prompt files", "custom agents"},
	},
	"kiro": {
		lead:             "You are Kiro working in this repository.",
		instructionsFile: ".kiro/steering/",
		command:          "Invoke the skill from the Kiro skill list.",
		agents:           "Custom agents may require explicit skill resources.",
		hooks:            "Hooks are documented; respect any configured hook.",
		features:         []string{"skills", "steering", "hooks"},
	},
	"trae": {
		lead:             "You are TRAE working in this repository. There is no command-line launch, so work inside the IDE.",
		instructionsFile: ".trae/rules/",
		command:          "Invoke the skill from the TRAE skill picker.",
		agents:           "No subagents.",
		hooks:            "No hooks.",
		features:         []string{"skills", "rules"},
	},
}

func genericSpec(t registry.Target) spec {
	label := t.DisplayName
	if label == "" {
		label = t.ID
	}
	instr := "AGENTS.md"
	switch t.ID {
	case "gemini":
		instr = "GEMINI.md"
	case "cursor":
		instr = ".cursor/rules/"
	}
	command := "Invoke the skill from the tool's skill list."
	if c, ok := t.Capabilities["commands"]; ok && strings.Contains(c, "documented") {
		command = "Skill invocation is documented for this tool."
	}
	return spec{
		lead:             fmt.Sprintf("You are %s working in this repository.", label),
		instructionsFile: instr,
		command:          command,
		agents:           "Subagents are not implemented for this tool.",
		hooks:            "Hooks are not implemented for this tool.",
		features:         []string{"skills"},
	}
}

// For returns the prompt profile for one tool. Unknown ids still produce a
// usable generic profile instead of an error.
func For(id string) Tool {
	t, ok := registry.Find(id)
	if !ok {
		t = registry.Target{ID: id, DisplayName: id}
	}
	dir := t.ProjectDirectory
	if dir == "" {
		dir = "."
	}
	skillsDir := strings.TrimRight(dir, "/") + "/skills/"

	sp, known := specByID[id]
	if !known {
		sp = genericSpec(t)
	}
	return Tool{
		ID:               t.ID,
		Label:            t.DisplayName,
		Vendor:           t.Vendor,
		CLI:              t.CLI,
		Lead:             sp.lead,
		SkillsDir:        skillsDir,
		InstructionsFile: sp.instructionsFile,
		Command:          sp.command,
		Agents:           sp.agents,
		Hooks:            sp.hooks,
		Features:         sp.features,
	}
}

// SortedIDs lists every registry target so the UI can switch between them.
func SortedIDs() []string {
	all := registry.All()
	ids := make([]string, 0, len(all))
	for _, t := range all {
		ids = append(ids, t.ID)
	}
	sort.Strings(ids)
	return ids
}

// Generate renders the full prompt text for one tool at one repository root.
func Generate(id, root string) string {
	t := For(id)
	var b strings.Builder
	fmt.Fprintf(&b, "# Context Forge — analysis prompt (for %s)\n\n", t.Label)
	fmt.Fprintf(&b, "%s\n\n", t.Lead)
	if root != "" {
		fmt.Fprintf(&b, "Repository root: %s\n\n", root)
	}
	fmt.Fprintf(&b, "Install the skill into this project:\n\n    ctxforge init --agent %s\n\n", t.ID)
	fmt.Fprintf(&b, "It is written to `%s`.\n\n", t.SkillsDir)
	b.WriteString("Use the ctxforge-analyze skill to investigate this project and produce a technology-neutral\n")
	b.WriteString("reconstruction of its purpose, capabilities, data, interfaces, security and operations.\n")
	b.WriteString("Every claim needs evidence, or it must be marked unknown.\n\n")
	b.WriteString("## What this tool exposes\n\n")
	fmt.Fprintf(&b, "- Skill directory: `%s`\n", t.SkillsDir)
	fmt.Fprintf(&b, "- Instructions file: `%s`\n", t.InstructionsFile)
	fmt.Fprintf(&b, "- Invocation: %s\n", t.Command)
	fmt.Fprintf(&b, "- Subagents: %s\n", t.Agents)
	fmt.Fprintf(&b, "- Hooks: %s\n\n", t.Hooks)
	b.WriteString("## First steps\n\n")
	b.WriteString("1. Run `ctxforge extract` for language-neutral facts.\n")
	b.WriteString("2. Use `ctxforge search` and `ctxforge pack` to locate and read the files.\n")
	b.WriteString("3. For each gap or contradiction, ask the user a question; persist it under `.ai-context/questions/`.\n")
	return b.String()
}
