// Package agent defines project skill locations and supported interactive CLI launches.
package agent

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	if _, err := Plan(root, a); err != nil {
		return false, err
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
			if err = os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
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
	path := filepath.Join(dir, "SKILL.md")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		if err = Verify(root, a); err != nil {
			return false, err
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, writeErr := f.Write(skills.Analyze)
	closeErr := f.Close()
	if writeErr != nil {
		return false, writeErr
	}
	if closeErr != nil {
		return false, closeErr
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
	path := SkillPath(root, a)
	info, err = os.Lstat(path)
	if err != nil {
		return fmt.Errorf("skill not installed: run ctxforge init --agent %s", a.Name)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("skill must be a regular file: %s", path)
	}
	if info.Size() != int64(len(skills.Analyze)) {
		return fmt.Errorf("skill differs from embedded version; preserve and review %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, skills.Analyze) {
		return fmt.Errorf("skill differs from embedded version; preserve and review %s", path)
	}
	return nil
}

// Args uses documented agent-specific CLI flags; no shell or permission bypass.
func Args(a Adapter, model, effort string) ([]string, error) {
	if strings.HasPrefix(model, "-") || strings.ContainsAny(model, "\r\n\x00") {
		return nil, fmt.Errorf("invalid model")
	}
	if a.Executable == "" {
		return nil, fmt.Errorf("%s has no supported CLI launch; use the skill in its IDE", a.Name)
	}
	args := []string{}
	prompt := "Use the ctxforge-analyze skill to investigate this project. Follow its safety requirements and ask for clarification where needed."
	switch a.Name {
	case "claude":
		if model != "" {
			args = append(args, "--model", model)
		}
		if effort != "" {
			if !oneOf(effort, "low", "medium", "high", "max") {
				return nil, fmt.Errorf("Claude effort must be low, medium, high, or max")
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
				return nil, fmt.Errorf("Codex effort must be minimal, low, medium, high, or xhigh")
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
	default:
		return nil, fmt.Errorf("unsupported agent")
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
