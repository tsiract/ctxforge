// Package registry describes documented integration capabilities; it does not imply installation.
package registry

type Target struct {
	RegistryVersion  int      `json:"registry_version"`
	ID               string   `json:"id"`
	DisplayName      string   `json:"display_name"`
	Vendor           string   `json:"vendor"`
	Variants         []string `json:"variants"`
	Format           string   `json:"format"`
	ProjectDirectory string   `json:"project_skill_directory"`
	UserDirectory    string   `json:"user_skill_directory"`
	CLI              string   `json:"cli,omitempty"`
	// Install is the official install/documentation URL for the tool's CLI. It
	// backs the safeguard shown when a required CLI is not found on the machine.
	Install         string            `json:"install,omitempty"`
	ConfigDirectory string            `json:"config_directory"`
	Capabilities    map[string]string `json:"capabilities"`
	Documentation   []string          `json:"documentation"`
	VerifiedDate    string            `json:"verified_date"`
	Verification    string            `json:"verification"`
	MinimumVersion  string            `json:"minimum_version"`
	Limitations     []string          `json:"limitations"`
}

func target(id, name, vendor, proj, user, cli, config string, variants, docs []string, caps map[string]string, lim ...string) Target {
	return Target{RegistryVersion: 1, ID: id, DisplayName: name, Vendor: vendor, Variants: variants, Format: "Agent Skills SKILL.md with YAML frontmatter", ProjectDirectory: proj, UserDirectory: user, CLI: cli, ConfigDirectory: config, Capabilities: caps, Documentation: docs, VerifiedDate: "2026-12-12", Verification: "official documentation reviewed 2026-12-12; installed product behavior not tested", MinimumVersion: "unknown", Limitations: lim}
}

// skillsOnly is the capability map for a target that only receives skill files.
func skillsOnly(note string) map[string]string {
	return map[string]string{
		"skills":       "documented; installation implemented",
		"instructions": "documented; not installed",
		"commands":     "not installed",
		"agents":       "not implemented",
		"hooks":        "not implemented",
		"notes":        note,
	}
}

// installURLs maps a target id to the official page that installs or documents
// its CLI. It is the safeguard a user is pointed at when a CLI is absent.
var installURLs = map[string]string{
	"claude":      "https://code.claude.com/docs/en/quickstart",
	"codex":       "https://developers.openai.com/codex/cli",
	"copilot":     "https://docs.github.com/en/copilot/how-tos/set-up/install-copilot-cli",
	"cursor":      "https://cursor.com/docs/cli/installation",
	"trae":        "https://github.com/bytedance/trae-agent",
	"kiro":        "https://kiro.dev/docs/cli/",
	"gemini":      "https://geminicli.com/docs/get-started/installation",
	"opencode":    "https://opencode.ai/docs",
	"crush":       "https://github.com/charmbracelet/crush",
	"qwen":        "https://github.com/QwenLM/qwen-code",
	"amp":         "https://ampcode.com/manual",
	"antigravity": "https://antigravity.google/docs/cli/",
	"augment":     "https://docs.augmentcode.com/cli/overview",
	"cline":       "https://docs.cline.bot/cli",
	"kilo":        "https://kilo.ai/docs/code-with-ai/platforms/cli",
	"factory":     "https://docs.factory.ai/droid-exec/overview",
	"warp":        "https://docs.warp.dev",
	"devin":       "https://docs.devin.ai/cli",
	"zed":         "https://zed.dev/docs/ai/skills",
}

// installURL returns the documented install page for a target, falling back to
// its first documentation link.
func installURL(t Target) string {
	if u, ok := installURLs[t.ID]; ok {
		return u
	}
	if len(t.Documentation) > 0 {
		return t.Documentation[0]
	}
	return ""
}

// All returns every documented target with its CLI install URL derived. A
// target without a CLI is launched from its own chat instead.
func All() []Target {
	targets := []Target{
		target("claude", "Claude Code", "Anthropic", ".claude", ".claude", "claude", ".claude", []string{"CLI", "IDE integration"}, []string{"https://code.claude.com/docs/en/skills", "https://code.claude.com/docs/en/features-overview", "https://code.claude.com/docs/en/hooks"}, map[string]string{"skills": "documented; installation implemented", "instructions": "CLAUDE.md documented; not installed", "commands": "skills provide slash invocation", "agents": "subagents documented; not installed", "hooks": "documented; not installed"}, "Skill reload behavior varies by version."),
		target("codex", "OpenAI Codex", "OpenAI", ".agents", ".agents", "codex", ".codex", []string{"CLI", "IDE extension"}, []string{"https://developers.openai.com/codex/skills", "https://developers.openai.com/codex/guides/agents-md"}, map[string]string{"skills": "documented; installation implemented", "instructions": "AGENTS.md documented; not installed", "commands": "skill invocation documented", "agents": "configuration documented; not installed", "hooks": "unverified for this integration"}, "Project skill discovery depends on working directory."),
		target("copilot", "GitHub Copilot", "GitHub", ".github", ".copilot", "copilot", ".copilot", []string{"CLI", "editor extension", "cloud"}, []string{"https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-skills", "https://docs.github.com/en/copilot/reference/customization-cheat-sheet"}, map[string]string{"skills": "documented; installation implemented", "instructions": "repository and path-specific instructions documented; not installed", "commands": "prompt files documented; not installed", "agents": "custom agents documented; not installed", "hooks": "unverified for this integration"}, "Detecting the CLI does not detect an editor extension."),
		target("cursor", "Cursor", "Anysphere", ".cursor", ".cursor", "cursor-agent", ".cursor", []string{"IDE", "CLI"}, []string{"https://cursor.com/docs/context/skills", "https://cursor.com/docs/context/rules", "https://cursor.com/docs/cli/installation"}, map[string]string{"skills": "documented; installation implemented", "instructions": ".mdc rules documented; not installed", "commands": "documented; not installed", "agents": "not implemented", "hooks": "not implemented"}, "Cursor also reads .agents/skills; the native .cursor path is used here.", "The CLI binary is `cursor-agent` (the newer `agent` alias is too generic to detect safely); it runs one prompt headless with `-p`."),
		target("trae", "TRAE", "ByteDance", ".trae", ".trae", "trae-cli", ".trae", []string{"IDE", "CLI"}, []string{"https://docs.trae.ai/ide/skills", "https://docs.trae.ai/ide/rules", "https://github.com/bytedance/trae-agent"}, skillsOnly("shared .agents skill discovery is optional in settings; the native path is used"), "The CLI is the separate open-source Trae Agent (`trae-cli`, BYOK via its own config), not the TRAE IDE.", "Shared .agents skill discovery is optional in settings; native .trae path is used."),
		target("kiro", "Kiro", "AWS", ".kiro", ".kiro", "kiro-cli", ".kiro", []string{"IDE", "CLI"}, []string{"https://kiro.dev/docs/skills/", "https://kiro.dev/docs/steering/", "https://kiro.dev/docs/cli/v3/hooks/"}, map[string]string{"skills": "documented; installation implemented", "instructions": "steering documented; not installed", "commands": "skill invocation documented", "agents": "not implemented", "hooks": "documented; not installed"}, "Custom agents may require explicit skill resources; workspace trust affects discovery."),
		target("gemini", "Gemini CLI", "Google", ".gemini", ".gemini", "gemini", ".gemini", []string{"CLI", "IDE integration"}, []string{"https://github.com/google-gemini/gemini-cli/blob/main/docs/cli/skills.md", "https://geminicli.com/docs/get-started/installation"}, map[string]string{"skills": "documented; installation implemented", "instructions": "GEMINI.md documented; not installed", "commands": "gemini skills install documented; not used", "agents": "not implemented", "hooks": "not implemented"}, "Gemini CLI also reads .agents/skills; memory file name is configurable.", "Google moved most individual users to Antigravity CLI in 2026; the gemini binary still runs one prompt headless with `-p`."),
		target("opencode", "OpenCode", "SST", ".opencode", ".config/opencode", "opencode", ".config/opencode", []string{"CLI"}, []string{"https://opencode.ai/docs/skills", "https://opencode.ai/docs/instructions"}, skillsOnly("reads AGENTS.md with a CLAUDE.md fallback"), "Package name changed between releases; verify the installed binary before launch."),
		target("crush", "Charm Crush", "Charm", ".crush", ".config/crush", "crush", ".config/crush", []string{"CLI"}, []string{"https://github.com/charmbracelet/crush/blob/main/docs/integrations/03-skills.md"}, skillsOnly("also reads .agents/skills, .claude/skills and .cursor/skills"), "Provider and model configuration is local; this tool does not read it."),
		target("qwen", "Qwen Code", "Alibaba", ".qwen", ".qwen", "qwen", ".qwen", []string{"CLI"}, []string{"https://github.com/QwenLM/qwen-code/blob/main/docs/users/features/skills.md"}, skillsOnly("also reads QWEN.md and AGENTS.md as instructions"), "Model access depends on the account and region."),
		target("amp", "Sourcegraph Amp", "Sourcegraph", ".agents", ".agents", "amp", ".config/amp", []string{"CLI", "editor extension"}, []string{"https://ampcode.com/docs/customize/skills", "https://ampcode.com/docs/customize/agents-md"}, skillsOnly("shared .agents skills path; also reads .claude/skills"), "Thread sharing and remote execution settings are not inspected."),
		target("antigravity", "Google Antigravity", "Google", ".agents", ".agents", "agy", ".antigravity", []string{"CLI", "app"}, []string{"https://antigravity.google/docs/customization-discovery", "https://antigravity.google/docs/skills"}, skillsOnly("also recognises .agent and _agents layouts"), "Workspace layout and discovery rules changed during 2026; confirm with the installed version."),
		target("augment", "Augment Code", "Augment", ".augment", ".augment", "auggie", ".augment", []string{"CLI", "editor extension"}, []string{"https://docs.augmentcode.com/cli/skills", "https://docs.augmentcode.com/cli/rules"}, skillsOnly("rules live in .augment/rules and are not installed"), "Account and workspace context settings are not inspected."),
		target("cline", "Cline", "Cline", ".cline", ".cline", "cline", ".cline", []string{"CLI", "VS Code extension", "JetBrains extension"}, []string{"https://docs.cline.bot/customization/skills", "https://docs.cline.bot/features/cline-rules"}, skillsOnly("rules live in .clinerules and .cline/rules; not installed"), "Extension detection is not implemented."),
		target("kilo", "Kilo Code", "Kilo", ".kilocode", ".kilocode", "kilo", ".kilocode", []string{"CLI", "editor extension"}, []string{"https://kilo.ai/docs/customize/skills", "https://kilo.ai/docs/agent-behavior/custom-rules"}, skillsOnly("documentation also shows .kilo/skills; the .kilocode path is used here"), "Mode-specific rules are not installed."),
		target("factory", "Factory Droid", "Factory", ".factory", ".factory", "droid", ".factory", []string{"CLI"}, []string{"https://docs.factory.ai/harness/skills", "https://docs.factory.ai/cli/configuration/agents-md"}, skillsOnly("also reads .agents/skills and .agent/skills"), "Cloud and local execution differ; only files are installed."),
		target("warp", "Warp Agent", "Warp", ".warp", ".warp", "warp", ".warp", []string{"CLI", "terminal app"}, []string{"https://docs.warp.dev/agents/capabilities/skills"}, skillsOnly("also reads .agents/skills and several vendor skill paths"), "The terminal app also uses AGENTS.md and WARP.md; neither is installed.", "The `warp` command starts an interactive agent; no one-shot prompt flag is documented, so automated launch is refused. Automation uses the separate Oz CLI (`oz agent run`)."),
		target("devin", "Devin CLI", "Cognition", ".devin", ".devin", "devin", ".devin", []string{"CLI", "desktop app"}, []string{"https://docs.devin.ai/cli/extensibility/rules", "https://docs.windsurf.com/windsurf/cascade/memories"}, skillsOnly("legacy Windsurf paths .windsurf/rules and .windsurf/skills may also be read"), "Windsurf is renamed Devin Desktop; older projects may still use .windsurf paths."),
		target("zed", "Zed", "Zed Industries", ".agents", ".agents", "zed", ".config/zed", []string{"editor", "agent panel"}, []string{"https://zed.dev/docs/ai/skills", "https://zed.dev/docs/ai/instructions"}, skillsOnly("shared .agents skills path; instructions use the first matching rules file"), "The editor must be open for the agent panel; there is no supported launch prompt."),
	}
	for i := range targets {
		targets[i].Install = installURL(targets[i])
	}
	return targets
}

func Find(id string) (Target, bool) {
	for _, t := range All() {
		if t.ID == id {
			return t, true
		}
	}
	return Target{}, false
}
