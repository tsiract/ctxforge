// Package agent defines project skill locations and supported interactive CLI launches.
package agent

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tsiract/ctxforge/internal/registry"
	"github.com/tsiract/ctxforge/skills"
)

type Adapter struct{ Name, Directory, Executable string }

func All() []Adapter {
	var adapters []Adapter
	for _, t := range registry.All() {
		adapters = append(adapters, Adapter{t.ID, t.ProjectDirectory, t.CLI})
	}
	return adapters
}

func Find(name string) (Adapter, bool) {
	for _, a := range All() {
		if a.Name == name {
			return a, true
		}
	}
	return Adapter{}, false
}

func Available() []Adapter {
	var result []Adapter
	for _, a := range All() {
		if a.Executable != "" {
			if _, err := exec.LookPath(a.Executable); err == nil {
				result = append(result, a)
			}
		}
	}
	return result
}

func SkillPath(root string, a Adapter) string {
	return filepath.Join(root, a.Directory, "skills", "ctxforge-analyze", "SKILL.md")
}

// Install only creates missing directories and never follows pre-existing symlink components.
// Existing files are accepted only if identical; edits and conflicting files are preserved.
func Install(root string, a Adapter) (bool, error) {
	plan, err := Plan(root, a)
	if err != nil {
		return false, err
	}
	if plan == "current" {
		return false, nil
	}
	info, err := os.Lstat(root)
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, fmt.Errorf("project root must be a real directory, not a symlink")
	}
	dir := root
	for _, part := range []string{a.Directory, "skills", "ctxforge-analyze"} {
		dir = filepath.Join(dir, part)
		info, err = os.Lstat(dir)
		if os.IsNotExist(err) {
			if err = os.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
				return false, err
			}
			info, err = os.Lstat(dir)
		}
		if err != nil {
			return false, err
		}
		if !info.IsDir() {
			return false, fmt.Errorf("refusing non-directory or symlink: %s", dir)
		}
	}

	files, err := skills.Files()
	if err != nil {
		return false, err
	}
	// Install supporting resources first; SKILL.md becomes visible only after they exist.
	names := make([]string, 0, len(files))
	for name := range files {
		if name != "SKILL.md" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	names = append(names, "SKILL.md")
	for _, name := range names {
		if !validBundlePath(name) {
			return false, fmt.Errorf("invalid bundled path %q", name)
		}
		parts := strings.Split(name, "/")
		parent := dir
		for _, part := range parts[:len(parts)-1] {
			parent = filepath.Join(parent, part)
			err = os.Mkdir(parent, 0o700)
			if err != nil && !os.IsExist(err) {
				return false, err
			}
			entry, e := os.Lstat(parent)
			if e != nil || !entry.IsDir() {
				return false, fmt.Errorf("unsafe resource directory: %s", parent)
			}
		}
		path := filepath.Join(parent, parts[len(parts)-1])
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return false, fmt.Errorf("create skill file %s: %w", path, err)
		}
		_, writeErr := f.Write(files[name])
		closeErr := f.Close()
		if writeErr != nil {
			return false, writeErr
		}
		if closeErr != nil {
			return false, closeErr
		}
	}
	return true, nil
}

func Verify(root string, a Adapter) error {
	dir := root
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("project root must be a real directory")
	}
	for _, part := range []string{a.Directory, "skills", "ctxforge-analyze"} {
		dir = filepath.Join(dir, part)
		info, err = os.Lstat(dir)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("skill directory missing or unsafe: %s; run ctxforge init --agent %s", dir, a.Name)
		}
	}

	files, err := skills.Files()
	if err != nil {
		return err
	}
	for name, expected := range files {
		if !validBundlePath(name) {
			return fmt.Errorf("invalid bundled path")
		}
		path := dir
		parts := strings.Split(name, "/")
		for i, part := range parts {
			path = filepath.Join(path, part)
			info, err = os.Lstat(path)
			if err != nil {
				return fmt.Errorf("skill file missing or inaccessible: %s", path)
			}
			if i < len(parts)-1 {
				if !info.IsDir() {
					return fmt.Errorf("unsafe skill directory: %s", path)
				}
				continue
			}
			if !info.Mode().IsRegular() || info.Size() != int64(len(expected)) {
				return fmt.Errorf("skill differs from embedded version; preserve and review %s", path)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if !bytes.Equal(data, expected) {
				return fmt.Errorf("skill differs from embedded version; preserve and review %s", path)
			}
		}
	}
	return nil
}

func validBundlePath(name string) bool {
	if name == "" || strings.Contains(name, "\\") {
		return false
	}
	for _, p := range strings.Split(name, "/") {
		if p == "" || p == "." || p == ".." {
			return false
		}
	}
	return true
}

// defaultAgentPrompt launches the analysis from the command line.
const defaultAgentPrompt = "Use the ctxforge-analyze skill to investigate this project. Follow its safety requirements and ask for clarification where needed."

// Args uses documented agent-specific CLI flags; no shell or permission bypass.
func Args(a Adapter, model, effort string) ([]string, error) {
	return argsFor(a, model, effort, defaultAgentPrompt)
}

// LaunchArgs builds the argv to launch an adapter from the studio, where the
// prompt is the user's own text rather than the fixed analysis prompt. Only
// Claude Code and Codex accept a reasoning effort on the command line; Copilot
// and Kiro pick theirs in an interactive /model menu, so none is passed to them.
// A CLI with no documented launch flag is given the prompt as a plain
// positional argument, so an unrecognised tool still starts.
func LaunchArgs(a Adapter, effort, prompt string) ([]string, error) {
	switch a.Name {
	case "claude", "codex":
		return argsFor(a, "", effort, prompt)
	case "copilot", "kiro":
		return argsFor(a, "", "", prompt)
	case "trae":
		// Trae Agent (trae-cli) is a subcommand CLI: the task follows `run`.
		return argsFor(a, "", "", prompt)
	default:
		return []string{prompt}, nil
	}
}

func argsFor(a Adapter, model, effort, prompt string) ([]string, error) {
	if strings.HasPrefix(model, "-") || strings.ContainsAny(model, "\r\n\x00") {
		return nil, fmt.Errorf("invalid model")
	}
	if a.Executable == "" {
		return nil, fmt.Errorf("%s has no supported CLI launch; use the skill in its IDE", a.Name)
	}
	args := []string{}
	switch a.Name {
	case "claude":
		if model != "" {
			args = append(args, "--model", model)
		}
		if effort != "" {
			if !oneOf(effort, "low", "medium", "high", "max") {
				return nil, fmt.Errorf("claude effort must be low, medium, high, or max")
			}
			args = append(args, "--effort", effort)
		}
		args = append(args, prompt)
	case "codex":
		if model != "" {
			args = append(args, "--model", model)
		}
		if effort != "" {
			if !oneOf(effort, "minimal", "low", "medium", "high", "xhigh") {
				return nil, fmt.Errorf("codex effort must be minimal, low, medium, high, or xhigh")
			}
			args = append(args, "-c", `model_reasoning_effort="`+effort+`"`)
		}
		args = append(args, prompt)
	case "copilot":
		if effort != "" {
			return nil, fmt.Errorf("select effort inside Copilot using /model")
		}
		if model != "" {
			args = append(args, "--model", model)
		}
		args = append(args, "-i", prompt)
	case "kiro":
		if effort != "" {
			return nil, fmt.Errorf("select effort inside Kiro using /model")
		}
		args = append(args, "chat")
		if model != "" {
			args = append(args, "--model", model)
		}
		args = append(args, prompt)
	case "trae":
		// Trae Agent is a subcommand CLI: `trae-cli run "<task>"`. It takes the
		// model as `--model` and has no documented reasoning-effort flag, which
		// is configured inside the tool itself.
		args = append(args, "run")
		if model != "" {
			args = append(args, "--model", model)
		}
		args = append(args, prompt)
	default:
		return nil, fmt.Errorf("%s has no supported launch flags in this version; open its chat and ask it to use ctxforge-analyze", a.Name)
	}
	return args, nil
}

func oneOf(value string, choices ...string) bool {
	for _, s := range choices {
		if value == s {
			return true
		}
	}
	return false
}

// InstallHint is the safeguard shown when a tool cannot be launched: it names
// the CLI and points the user at the registry's official install URL. A tool
// with no documented CLI is told to use its IDE chat instead.
func InstallHint(id, name string) string {
	t, ok := registry.Find(id)
	if !ok || t.CLI == "" {
		return name + " has no supported CLI launch; open it and ask it to use ctxforge-analyze."
	}
	if t.Install != "" {
		return fmt.Sprintf("%s CLI (%s) is not installed. Install it, then retry: %s", name, t.CLI, t.Install)
	}
	return fmt.Sprintf("%s CLI (%s) is not installed.", name, t.CLI)
}
