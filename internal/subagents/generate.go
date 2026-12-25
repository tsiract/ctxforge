package subagents

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tsiract/ctxforge/internal/registry"
)

// Support describes whether a target has a documented native subagent format
// and where ctxforge would write the files.
type Support struct {
	Target        string   `json:"target"`
	Native        bool     `json:"native"`
	ProjectDir    string   `json:"project_dir,omitempty"`
	UserDir       string   `json:"user_dir,omitempty"`
	FilePattern   string   `json:"file_pattern,omitempty"`
	Frontmatter   []string `json:"frontmatter,omitempty"`
	Documentation string   `json:"documentation,omitempty"`
	Note          string   `json:"note,omitempty"`
}

// generator writes native subagent files for one target whose format is
// documented. Only frontmatter key names that have been observed are emitted; a
// target's tool-name restriction is written only for Claude, where the names are
// verified.
type generator struct {
	target      string
	projectDir  string
	userDir     string
	suffix      string
	frontmatter []string
	docs        string
	note        string
	build       func(Role, string) string
}

var generators = []generator{
	{
		target: "claude", projectDir: ".claude/agents", userDir: ".claude/agents", suffix: ".md",
		frontmatter: []string{"name", "description", "tools", "model"},
		docs:        "https://code.claude.com/docs/en/sub-agents",
		note:        "YAML frontmatter with name, description, tools and model; the tools list uses verified Claude tool names.",
		build:       buildClaude,
	},
	{
		target: "cursor", projectDir: ".cursor/agents", userDir: ".cursor/agents", suffix: ".md",
		frontmatter: []string{"name", "description", "model", "readonly", "is_background"},
		docs:        "https://cursor.com/docs/context/subagents",
		note:        "readonly is set from the role's write capability; the toolset is inherited and described in the body.",
		build:       buildCursor,
	},
	{
		target: "copilot", projectDir: ".github/agents", userDir: "", suffix: ".agent.md",
		frontmatter: []string{"name", "description", "model"},
		docs:        "https://docs.github.com/en/copilot/reference/custom-agents-configuration",
		note:        "custom agents use a .agent.md file; no documented user-scope directory is used here.",
		build:       buildCopilot,
	},
	{
		target: "gemini", projectDir: ".gemini/agents", userDir: ".gemini/agents", suffix: ".md",
		frontmatter: []string{"name", "description", "kind", "model"},
		docs:        "https://github.com/google-gemini/gemini-cli/blob/main/docs/cli/agents.md",
		note:        "kind: local marks a project subagent; the toolset is inherited and described in the body.",
		build:       buildGemini,
	},
	{
		target: "opencode", projectDir: ".opencode/agents", userDir: ".config/opencode/agents", suffix: ".md",
		frontmatter: []string{"description", "mode", "model"},
		docs:        "https://opencode.ai/docs/agents",
		note:        "mode: subagent marks the role as a delegatable subagent; the toolset is inherited.",
		build:       buildOpencode,
	},
	{
		target: "factory", projectDir: ".factory/droids", userDir: ".factory/droids", suffix: ".md",
		frontmatter: []string{"name", "description", "model"},
		docs:        "https://docs.factory.ai/cli/configuration/agents",
		note:        "a Droid is a Factory subagent; model defaults to inherit when unset.",
		build:       buildFactory,
	},
	{
		target: "kilo", projectDir: ".kilo/agent", userDir: "", suffix: ".md",
		frontmatter: []string{"description", "mode", "model"},
		docs:        "https://kilo.ai/docs/customize/agents",
		note:        "mode: subagent marks the role as delegatable; no documented user-scope directory is used here.",
		build:       buildKilo,
	},
}

func generatorFor(target string) (generator, bool) {
	for _, g := range generators {
		if g.target == target {
			return g, true
		}
	}
	return generator{}, false
}

func (g generator) support() Support {
	return Support{
		Target:        g.target,
		Native:        true,
		ProjectDir:    g.projectDir,
		UserDir:       g.userDir,
		FilePattern:   "*" + g.suffix,
		Frontmatter:   g.frontmatter,
		Documentation: g.docs,
		Note:          g.note,
	}
}

// Supports reports whether a target has a documented native subagent format.
func Supports(target string) bool {
	_, ok := generatorFor(target)
	return ok
}

// SupportFor returns the support description for a target. A target without a
// native format still receives the portable role contract, so it never reports
// an error, only native=false.
func SupportFor(target string) Support {
	if g, ok := generatorFor(target); ok {
		return g.support()
	}
	s := Support{Target: target, Native: false, Note: "no documented native subagent format; the portable role contract in .ai-context/agents/roles.md still applies."}
	if t, ok := registry.Find(target); ok && len(t.Documentation) > 0 {
		s.Documentation = t.Documentation[0]
	}
	return s
}

// SupportList returns the support description for every registered target, in
// the registry's stable order.
func SupportList() []Support {
	all := registry.All()
	out := make([]Support, 0, len(all))
	for _, t := range all {
		out = append(out, SupportFor(t.ID))
	}
	return out
}

// File is one generated file.
type File struct {
	Path string
	Data []byte
}

// nativeModel maps a model tier or literal to a target's own model name. Empty
// and inherit mean "use the target's default". Only Claude maps the tiers to
// concrete names; every other target keeps the given value or leaves it blank.
func nativeModel(target, value string) string {
	v := strings.TrimSpace(value)
	if v == "" || v == string(TierInherit) {
		return ""
	}
	if target == "claude" {
		switch Tier(v) {
		case TierSmall:
			return "haiku"
		case TierBalanced:
			return "sonnet"
		case TierLarge:
			return "opus"
		}
	}
	return v
}

// resolveTarget resolves a target and scope to the effective root, the role
// directory and the support descriptor. A target with no documented native
// format is still supported: it receives the portable role contract only, so
// resolveTarget does not error on it. Only a user-scope request for a target
// without a documented user directory is rejected.
func resolveTarget(root, target, scope string) (generator, bool, string, string, Support, error) {
	g, native := generatorFor(target)
	effRoot, dir := root, g.projectDir
	if scope == "user" {
		if !native || g.userDir == "" {
			return g, native, root, "", SupportFor(target),
				fmt.Errorf("%s has no documented user-scope subagent directory; use project scope", target)
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return g, native, root, "", SupportFor(target), err
		}
		effRoot, dir = home, g.userDir
	}
	return g, native, effRoot, dir, SupportFor(target), nil
}

// computeFiles builds the full file list for an effective root and role
// directory. The configuration and the portable document are always produced;
// native role files are produced only when the target has a native format.
func computeFiles(g generator, native bool, root, dir string, cfg Config) []File {
	files := []File{
		{Path: ConfigPath(root), Data: mustJSON(cfg)},
		{Path: PortablePath(root), Data: []byte(portableDoc(cfg))},
	}
	if !native {
		return files
	}
	for _, r := range Roles() {
		files = append(files, File{
			Path: filepath.Join(root, dir, r.ID+g.suffix),
			Data: []byte(g.build(r, nativeModel(g.target, cfg.ModelFor(r.ID)))),
		})
	}
	return files
}

// Install writes the configuration and the portable role contract for every
// target; a native target additionally gets one file per role. The
// configuration is replaced; role files are created only when absent, so a
// user's edits are preserved. A target without a native format never fails.
func Install(root, target, scope string, cfg Config) ([]Result, Support, error) {
	g, native, effRoot, dir, sup, err := resolveTarget(root, target, scope)
	if err != nil {
		return nil, sup, err
	}
	if native {
		if err := os.MkdirAll(filepath.Join(effRoot, dir), 0o700); err != nil {
			return nil, sup, err
		}
	}
	files := computeFiles(g, native, effRoot, dir, cfg)
	results := make([]Result, 0, len(files))
	for _, f := range files {
		if f.Path == ConfigPath(effRoot) {
			if err := SaveConfig(effRoot, cfg); err != nil {
				return nil, sup, err
			}
			results = append(results, Result{Path: f.Path, Status: "written"})
			continue
		}
		created, err := writeNew(f.Path, f.Data)
		if err != nil {
			return nil, sup, err
		}
		status := "created"
		if !created {
			status = "preserved"
		}
		results = append(results, Result{Path: f.Path, Status: status})
	}
	return results, sup, nil
}

// Plan reports what Install would do without writing anything.
func Plan(root, target, scope string, cfg Config) ([]Result, Support, error) {
	g, native, effRoot, dir, sup, err := resolveTarget(root, target, scope)
	if err != nil {
		return nil, sup, err
	}
	files := computeFiles(g, native, effRoot, dir, cfg)
	results := make([]Result, 0, len(files))
	for _, f := range files {
		status := "would create"
		if f.Path == ConfigPath(effRoot) {
			status = "would write"
		}
		if existing, err := os.ReadFile(f.Path); err == nil {
			switch {
			case f.Path == ConfigPath(effRoot):
				status = "would write"
			case bytes.Equal(existing, f.Data):
				status = "already present (identical)"
			default:
				status = "exists (left unchanged)"
			}
		}
		results = append(results, Result{Path: f.Path, Status: status})
	}
	return results, sup, nil
}

func capStrings(caps []Capability) []string {
	out := make([]string, 0, len(caps))
	for _, c := range caps {
		out = append(out, string(c))
	}
	return out
}

func hasCap(caps []Capability, want Capability) bool {
	for _, c := range caps {
		if c == want {
			return true
		}
	}
	return false
}

// claudeToolNames maps a capability to verified Claude Code tool names. Only
// Claude gets an explicit tools list; other targets inherit their toolset.
var claudeToolNames = map[Capability][]string{
	CapRead:  {"Read", "Grep", "Glob"},
	CapWrite: {"Write", "Edit"},
	CapShell: {"Bash"},
	CapWeb:   {"WebFetch", "WebSearch"},
}

func claudeTools(caps []Capability) string {
	var names []string
	for _, c := range []Capability{CapRead, CapWrite, CapShell, CapWeb} {
		if hasCap(caps, c) {
			names = append(names, claudeToolNames[c]...)
		}
	}
	return strings.Join(names, ", ")
}

// quote renders a YAML scalar safely, leaving booleans unquoted.
func quote(s string) string {
	if s == "true" || s == "false" {
		return s
	}
	return "\"" + strings.ReplaceAll(strings.ReplaceAll(s, "\\", "\\\\"), "\"", "\\\"") + "\""
}

func boolStr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func frontmatter(fields [][2]string) string {
	var b strings.Builder
	b.WriteString("---\n")
	for _, f := range fields {
		if f[1] == "" {
			continue
		}
		b.WriteString(f[0])
		b.WriteString(": ")
		b.WriteString(quote(f[1]))
		b.WriteString("\n")
	}
	b.WriteString("---\n")
	return b.String()
}

func docBody(r Role) string {
	var b strings.Builder
	b.WriteString("<!-- " + marker + " -->\n\n")
	b.WriteString(r.Instructions)
	b.WriteString("\n\nCapabilities: ")
	b.WriteString(strings.Join(capStrings(r.Capabilities), ", "))
	b.WriteString(".\n")
	return b.String()
}

func buildClaude(r Role, model string) string {
	fm := frontmatter([][2]string{
		{"name", r.ID},
		{"description", r.Summary},
		{"tools", claudeTools(r.Capabilities)},
		{"model", model},
	})
	return fm + "\n" + docBody(r)
}

func buildCursor(r Role, model string) string {
	fm := frontmatter([][2]string{
		{"name", r.ID},
		{"description", r.Summary},
		{"model", model},
		{"readonly", boolStr(!hasCap(r.Capabilities, CapWrite))},
		{"is_background", "false"},
	})
	return fm + "\n" + docBody(r)
}

func buildCopilot(r Role, model string) string {
	fm := frontmatter([][2]string{
		{"name", r.ID},
		{"description", r.Summary},
		{"model", model},
	})
	return fm + "\n" + docBody(r)
}

func buildGemini(r Role, model string) string {
	fm := frontmatter([][2]string{
		{"name", r.ID},
		{"description", r.Summary},
		{"kind", "local"},
		{"model", model},
	})
	return fm + "\n" + docBody(r)
}

func buildOpencode(r Role, model string) string {
	fm := frontmatter([][2]string{
		{"description", r.Summary},
		{"mode", "subagent"},
		{"model", model},
	})
	return fm + "\n" + docBody(r)
}

func buildFactory(r Role, model string) string {
	if model == "" {
		model = string(TierInherit)
	}
	fm := frontmatter([][2]string{
		{"name", r.ID},
		{"description", r.Summary},
		{"model", model},
	})
	return fm + "\n" + docBody(r)
}

func buildKilo(r Role, model string) string {
	fm := frontmatter([][2]string{
		{"description", r.Summary},
		{"mode", "subagent"},
		{"model", model},
	})
	return fm + "\n" + docBody(r)
}

// portableDoc writes the tool-agnostic role contract that every target can use,
// whether or not it has a native subagent format.
func portableDoc(cfg Config) string {
	var b strings.Builder
	b.WriteString("<!-- " + marker + " -->\n\n")
	b.WriteString("# ctxforge agent roles\n\n")
	b.WriteString("This is a tool-agnostic role contract. Any agent that reads Markdown can follow it; it does not depend on a native subagent format. ")
	b.WriteString("Hand this file to the agent and ask it to adopt the roles it needs.\n\n")
	main := cfg.MainModel
	if strings.TrimSpace(main) == "" {
		main = "(inherit the agent's current model)"
	}
	b.WriteString("Main agent model: " + main + "\n\n")
	b.WriteString("| Role | Model | Capabilities |\n| --- | --- | --- |\n")
	for _, r := range Roles() {
		b.WriteString("| " + r.Title + " (`" + r.ID + "`) | " + cfg.ModelFor(r.ID) + " | " + strings.Join(capStrings(r.Capabilities), ", ") + " |\n")
	}
	b.WriteString("\n")
	for _, r := range Roles() {
		b.WriteString("## " + r.Title + "\n\n")
		b.WriteString(r.Summary + "\n\n")
		b.WriteString(r.Instructions + "\n\n")
	}
	b.WriteString("## Compatibility\n\n")
	b.WriteString("Model tiers (small, balanced, large, inherit) map to each tool's own models. ctxforge does not invent model names. ")
	b.WriteString("Native subagent files are written only for targets whose format is documented; every other target uses this file directly.\n")
	return b.String()
}
