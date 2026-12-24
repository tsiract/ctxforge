// Package setup performs the project preparation that `ctxforge init` and
// `ctxforge setup` run: it installs the analysis skill for a tool, scaffolds the
// shared configuration, creates the local state directory, installs the
// integration templates and the subagent roles, records the setup, and refreshes
// the local memory of what ctxforge observed about the project.
//
// The CLI and the local server both call this package, so a project initialized
// from the terminal and one initialized from the UI end up identical. The
// interactive parts (choosing an agent, printing progress) stay with the caller.
package setup

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/tsiract/ctxforge/internal/agent"
	"github.com/tsiract/ctxforge/internal/config"
	"github.com/tsiract/ctxforge/internal/integrations"
	"github.com/tsiract/ctxforge/internal/subagents"
)

// StateDirName is the per-project ctxforge state directory.
const StateDirName = ".ai-context"

// Record is the on-disk record of the last setup. It is disposable state, not
// configuration; deleting it only means the next setup asks for an agent.
type Record struct {
	Schema    int    `json:"schema"`
	Version   string `json:"ctxforge_version"`
	Agent     string `json:"agent"`
	SkillPath string `json:"skill_path"`
	Updated   string `json:"updated"`
}

// Result reports what a Run created or left in place.
type Result struct {
	Agent            string   `json:"agent"`
	SkillCreated     bool     `json:"skillCreated"`
	SkillPath        string   `json:"skillPath"`
	ConfigFiles      []string `json:"configFiles"`
	StateDir         string   `json:"stateDir"`
	IntegrationPaths []string `json:"integrationPaths"`
	Subagents        int      `json:"subagents"`
	SubagentTarget   string   `json:"subagentTarget"`
	MemoryPath       string   `json:"memoryPath"`
	Updated          string   `json:"updated"`
}

// StatePath is the file a successful setup writes to mark the project ready.
func StatePath(root string) string {
	return filepath.Join(root, StateDirName, "setup.json")
}

// Load reads the setup record. It returns an error when the project has never
// been set up, which is how callers tell "initialized" from "not yet".
func Load(root string) (Record, error) {
	data, err := os.ReadFile(StatePath(root))
	if err != nil {
		return Record{}, err
	}
	var rec Record
	if err := json.Unmarshal(data, &rec); err != nil {
		return Record{}, err
	}
	return rec, nil
}

// Run performs the preparation steps and records the setup. It is safe to call
// repeatedly: it installs the skill only when missing, creates only missing
// state, and never overwrites files a user has changed.
func Run(root string, a agent.Adapter, version string) (Result, error) {
	res := Result{Agent: a.Name, SkillPath: filepath.ToSlash(agent.SkillPath(root, a))}

	created, err := agent.Install(root, a)
	if err != nil {
		return res, err
	}
	res.SkillCreated = created

	cfgFiles, err := config.Scaffold(root)
	if err != nil {
		return res, err
	}
	res.ConfigFiles = cfgFiles

	stateDir, err := ensureStateDir(root)
	if err != nil {
		return res, err
	}
	res.StateDir = filepath.ToSlash(stateDir)

	installed, err := integrations.Install(root, nil)
	if err != nil {
		return res, err
	}
	for _, r := range installed {
		res.IntegrationPaths = append(res.IntegrationPaths, filepath.ToSlash(r.Path))
	}

	cfg, err := subagents.LoadOrConfig(root)
	if err != nil {
		return res, err
	}
	sub, sup, err := subagents.Install(root, a.Name, "project", cfg)
	if err != nil {
		return res, err
	}
	res.Subagents = len(sub)
	res.SubagentTarget = sup.Target

	rec := Record{
		Schema: 1, Version: version, Agent: a.Name,
		SkillPath: res.SkillPath, Updated: time.Now().UTC().Format(time.RFC3339),
	}
	if err := Save(root, rec); err != nil {
		return res, err
	}
	// Memory is an auxiliary observation log, not configuration, so a refresh
	// that fails never fails the setup; the previous record is simply left.
	if _, err := RecordMemory(root, version, nil); err == nil {
		res.MemoryPath = filepath.ToSlash(MemoryPath(root))
	}
	res.Updated = rec.Updated
	return res, nil
}

// Save writes the setup record under <root>/.ai-context/setup.json. The state
// directory must already exist (Run creates it before saving).
func Save(root string, rec Record) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(StatePath(root), append(data, '\n'), 0o600)
}

// ensureStateDir creates <root>/.ai-context and refuses a non-directory or
// symlink at that path.
func ensureStateDir(root string) (string, error) {
	dir := filepath.Join(root, StateDirName)
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", fmt.Errorf("create state directory: %w", err)
		}
		return dir, nil
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("state path is not a directory: %s", dir)
	}
	return dir, nil
}
