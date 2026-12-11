// Package registry describes documented integration capabilities; it does not imply installation.
package registry

type Target struct {
	RegistryVersion  int               `json:"registry_version"`
	ID               string            `json:"id"`
	DisplayName      string            `json:"display_name"`
	Vendor           string            `json:"vendor"`
	Variants         []string          `json:"variants"`
	Format           string            `json:"format"`
	ProjectDirectory string            `json:"project_skill_directory"`
	UserDirectory    string            `json:"user_skill_directory"`
	CLI              string            `json:"cli,omitempty"`
	ConfigDirectory  string            `json:"config_directory"`
	Capabilities     map[string]string `json:"capabilities"`
	Documentation    []string          `json:"documentation"`
	VerifiedDate     string            `json:"verified_date"`
	Verification     string            `json:"verification"`
	MinimumVersion   string            `json:"minimum_version"`
	Limitations      []string          `json:"limitations"`
}

func target(id, name, vendor, proj, user, cli, config string, variants, docs []string, caps map[string]string, lim ...string) Target {
	return Target{RegistryVersion: 1, ID: id, DisplayName: name, Vendor: vendor, Variants: variants, Format: "Agent Skills SKILL.md with YAML frontmatter", ProjectDirectory: proj, UserDirectory: user, CLI: cli, ConfigDirectory: config, Capabilities: caps, Documentation: docs, VerifiedDate: "2026-12-11", Verification: "official documentation reviewed; installed product behavior not tested", MinimumVersion: "unknown", Limitations: lim}
}
func All() []Target {
	return []Target{
		target("claude", "Claude Code", "Anthropic", ".claude", ".claude", "claude", ".claude", []string{"CLI", "IDE integration"}, []string{"https://code.claude.com/docs/en/skills", "https://code.claude.com/docs/en/features-overview", "https://code.claude.com/docs/en/hooks"}, map[string]string{"skills": "documented; installation implemented", "instructions": "CLAUDE.md documented; not installed", "commands": "skills provide slash invocation", "agents": "subagents documented; not installed", "hooks": "documented; not installed"}, "Skill reload behavior varies by version."),
		target("codex", "OpenAI Codex", "OpenAI", ".agents", ".agents", "codex", ".codex", []string{"CLI", "IDE extension"}, []string{"https://developers.openai.com/codex/skills", "https://developers.openai.com/codex/guides/agents-md"}, map[string]string{"skills": "documented; installation implemented", "instructions": "AGENTS.md documented; not installed", "commands": "skill invocation documented", "agents": "configuration documented; not installed", "hooks": "unverified for this integration"}, "Project skill discovery depends on working directory."),
		target("copilot", "GitHub Copilot", "GitHub", ".github", ".copilot", "copilot", ".copilot", []string{"CLI", "editor extension", "cloud"}, []string{"https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-skills", "https://docs.github.com/en/copilot/reference/customization-cheat-sheet"}, map[string]string{"skills": "documented; installation implemented", "instructions": "repository and path-specific instructions documented; not installed", "commands": "prompt files documented; not installed", "agents": "custom agents documented; not installed", "hooks": "unverified for this integration"}, "Detecting the CLI does not detect an editor extension."),
		target("cursor", "Cursor", "Anysphere", ".cursor", ".cursor", "", ".cursor", []string{"IDE"}, []string{"https://cursor.com/docs/skills.md", "https://cursor.com/docs/context/rules", "https://cursor.com/docs/customize-cursor"}, map[string]string{"skills": "documented; installation implemented", "instructions": ".mdc rules documented; not installed", "commands": "documented; not installed", "agents": "not implemented", "hooks": "not implemented"}, "User skills are not automatically available to hosted cloud agents."),
		target("trae", "TRAE", "ByteDance", ".trae", ".trae", "", ".trae", []string{"IDE"}, []string{"https://docs.trae.ai/ide/skills", "https://docs.trae.ai/ide/rules", "https://docs.trae.ai/ide/changelog"}, map[string]string{"skills": "documented; installation implemented", "instructions": "rules documented; not installed", "commands": "documented; not installed", "agents": "not implemented", "hooks": "unverified for this integration"}, "Shared .agents skill discovery is optional in settings; native .trae path is used."),
		target("kiro", "Kiro", "AWS", ".kiro", ".kiro", "kiro-cli", ".kiro", []string{"IDE", "CLI"}, []string{"https://kiro.dev/docs/skills/", "https://kiro.dev/docs/steering/", "https://kiro.dev/docs/cli/v3/hooks/"}, map[string]string{"skills": "documented; installation implemented", "instructions": "steering documented; not installed", "commands": "skill invocation documented", "agents": "not implemented", "hooks": "documented; not installed"}, "Custom agents may require explicit skill resources; workspace trust affects discovery."),
	}
}
func Find(id string) (Target, bool) {
	for _, t := range All() {
		if t.ID == id {
			return t, true
		}
	}
	return Target{}, false
}
