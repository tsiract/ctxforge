// Package subagents defines portable, tool-agnostic agent roles and writes
// native subagent files for the targets whose format is documented.
//
// A role is a contract: a title, a summary, instructions, a model tier and a
// capability set. The contract stays valid whether or not the target has a
// native subagent format, so the same configuration works for every tool. The
// model tier abstracts over each tool's concrete model names; ctxforge never
// invents a model name it has not seen documented.
package subagents

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// SchemaVersion changes when the config layout changes.
const SchemaVersion = 1

// marker labels files and documents this package generated, so a reader can
// tell them apart from hand-written content.
const marker = "ctxforge:generated"

// Tier is a model-size keyword that every target can map to its own models.
type Tier string

const (
	TierSmall    Tier = "small"
	TierBalanced Tier = "balanced"
	TierLarge    Tier = "large"
	TierInherit  Tier = "inherit"
)

// Capability is a coarse permission a role needs, independent of any tool's
// concrete tool names.
type Capability string

const (
	CapRead  Capability = "read"
	CapWrite Capability = "write"
	CapShell Capability = "shell"
	CapWeb   Capability = "web"
)

// Role is one reusable agent contract.
type Role struct {
	ID           string       `json:"id"`
	Title        string       `json:"title"`
	Summary      string       `json:"summary"`
	Instructions string       `json:"instructions"`
	Tier         Tier         `json:"tier"`
	Capabilities []Capability `json:"capabilities"`
}

// Roles returns the built-in role set. The order is stable and is the order the
// generated files and documents use.
func Roles() []Role {
	return []Role{
		{
			ID:      "researcher",
			Title:   "Researcher",
			Summary: "Explores the codebase and external documentation, opens links, and reports evidence without changing source.",
			Instructions: "Gather the facts the main agent asked for, then stop. Read the repository and, when the task needs it, open official documentation with the available web tools. " +
				"Quote the smallest useful evidence and always cite the file path or URL it came from. Separate what you verified from what you inferred. " +
				"Never edit source files, never run destructive commands, and do not summarise beyond the evidence you actually collected.",
			Tier:         TierSmall,
			Capabilities: []Capability{CapRead, CapWeb},
		},
		{
			ID:      "documenter",
			Title:   "Documenter",
			Summary: "Turns verified findings into a concise, evidence-linked document.",
			Instructions: "Write only documentation files. Keep every claim tied to evidence you were given or read; mark anything unknown as unknown rather than guessing. " +
				"Preserve existing content: extend or add files instead of rewriting them. Prefer plain, concrete language and short sections. " +
				"Do not invent APIs, versions or behaviour that the evidence does not support.",
			Tier:         TierBalanced,
			Capabilities: []Capability{CapRead, CapWrite},
		},
		{
			ID:      "coder",
			Title:   "Coder",
			Summary: "Implements one scoped change and runs the project's own checks.",
			Instructions: "Make the smallest change that satisfies the task and nothing more. Follow the existing style and structure. " +
				"Run the repository's formatted, build and test commands after editing and report their real output. " +
				"Do not refactor unrelated code, add dependencies, or change behaviour beyond the request. Report exactly what changed and what you could not verify.",
			Tier:         TierSmall,
			Capabilities: []Capability{CapRead, CapWrite, CapShell},
		},
		{
			ID:      "reviewer",
			Title:   "Reviewer",
			Summary: "Independently reviews a change for correctness, risk and missing tests.",
			Instructions: "Read the change and its surrounding code, then run the project's tests and static analysis where available. " +
				"Report findings by severity, each with a concrete file path, the observed behaviour and why it matters. " +
				"Do not edit files; describe the fix instead. Say clearly when you found no problem, and never approve by default.",
			Tier:         TierBalanced,
			Capabilities: []Capability{CapRead, CapShell},
		},
		{
			ID:      "operator",
			Title:   "Operator",
			Summary: "Runs build, test and packaging commands and reports their results.",
			Instructions: "Run only documented, non-destructive commands. Capture the exact command and its output. " +
				"Stop and ask before anything that deletes data, rewrites history, publishes, deploys or spends money. " +
				"Report the exit status and the relevant lines; do not paraphrase results you did not observe.",
			Tier:         TierSmall,
			Capabilities: []Capability{CapRead, CapShell},
		},
	}
}

// RoleByID returns one role by its identifier.
func RoleByID(id string) (Role, bool) {
	for _, r := range Roles() {
		if r.ID == id {
			return r, true
		}
	}
	return Role{}, false
}

// DefaultModelFor returns the default model tier for a role. Unknown roles
// inherit the main agent.
func DefaultModelFor(id string) Tier {
	if r, ok := RoleByID(id); ok {
		return r.Tier
	}
	return TierInherit
}

// RoleSetting is the per-role configuration a user can change.
type RoleSetting struct {
	Model string `json:"model"`
}

// Config is the on-disk subagent configuration.
type Config struct {
	SchemaVersion int                    `json:"schema_version"`
	MainModel     string                 `json:"main_model"`
	Roles         map[string]RoleSetting `json:"roles"`
}

// DefaultConfig returns the configuration used before any user changes.
func DefaultConfig() Config {
	c := Config{SchemaVersion: SchemaVersion, Roles: map[string]RoleSetting{}}
	for _, r := range Roles() {
		c.Roles[r.ID] = RoleSetting{Model: string(r.Tier)}
	}
	return c
}

// Normalize fills in missing fields without overwriting a value the user set.
func (c *Config) Normalize() {
	if c.SchemaVersion == 0 {
		c.SchemaVersion = SchemaVersion
	}
	if c.Roles == nil {
		c.Roles = map[string]RoleSetting{}
	}
	for _, r := range Roles() {
		if _, ok := c.Roles[r.ID]; !ok {
			c.Roles[r.ID] = RoleSetting{Model: string(r.Tier)}
		}
	}
}

// ModelFor returns the configured model for a role, falling back to the role's
// default tier and then to inheritance.
func (c Config) ModelFor(id string) string {
	if s, ok := c.Roles[id]; ok && s.Model != "" {
		return s.Model
	}
	return string(DefaultModelFor(id))
}

// ConfigPath is the generated configuration file.
func ConfigPath(root string) string {
	return filepath.Join(root, ".ai-context", "agents", "subagents.json")
}

// PortablePath is the tool-agnostic role contract any agent can read.
func PortablePath(root string) string {
	return filepath.Join(root, ".ai-context", "agents", "roles.md")
}

// LoadConfig reads the configuration and normalizes it. A missing or invalid
// file returns an error so the caller can fall back to defaults.
func LoadConfig(root string) (Config, error) {
	data, err := os.ReadFile(ConfigPath(root))
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err = json.Unmarshal(data, &c); err != nil {
		return Config{}, err
	}
	c.Normalize()
	return c, nil
}

// LoadOrConfig returns the stored configuration, or defaults when none exists.
func LoadOrConfig(root string) (Config, error) {
	if c, err := LoadConfig(root); err == nil {
		return c, nil
	}
	return DefaultConfig(), nil
}

// SaveConfig writes the configuration atomically. It is the user's own file and
// is replaced so re-running install preserves the choices already recorded.
func SaveConfig(root string, c Config) error {
	path := ConfigPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data := mustJSON(c)
	tmp, err := os.CreateTemp(filepath.Dir(path), ".subagents-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err = tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	return os.Rename(name, path)
}

// Result reports one written or planned file.
type Result struct {
	Path   string `json:"path"`
	Status string `json:"status"`
}

func mustJSON(v any) []byte {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return []byte("{}\n")
	}
	return append(data, '\n')
}

// writeNew writes data only when path does not exist and reports whether it
// created the file. An existing file is never replaced.
func writeNew(path string, data []byte) (bool, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return false, nil
		}
		return false, err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(path)
		return false, writeErr
	}
	return true, nil
}
