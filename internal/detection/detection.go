// Package detection performs bounded, offline metadata probes; it never executes candidates.
package detection

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/tsiract/ctxforge/internal/registry"
)

type Environment struct {
	OS, Home, Path, LocalAppData, ProgramFiles, AppData, ProgramData string
}
type Signal struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
}
type Result struct {
	ID                    string   `json:"id"`
	CLIExecutables        []string `json:"cli_executables"`
	IDEExecutables        []string `json:"ide_executables"`
	ConfigDirectoryExists bool     `json:"config_directory_exists"`
	InstalledEvidence     bool     `json:"installed_evidence"`
	Version               string   `json:"version"`
	Running               string   `json:"running"`
	Authentication        string   `json:"authentication"`
	Signals               []Signal `json:"signals"`
}

func Current() Environment {
	home, _ := os.UserHomeDir()
	return Environment{OS: runtime.GOOS, Home: home, Path: os.Getenv("PATH"), LocalAppData: os.Getenv("LOCALAPPDATA"), ProgramFiles: os.Getenv("ProgramFiles"), AppData: os.Getenv("APPDATA"), ProgramData: os.Getenv("ProgramData")}
}

func Detect(env Environment) []Result {
	results := make([]Result, 0, len(registry.All()))
	for _, t := range registry.All() {
		r := Result{ID: t.ID, CLIExecutables: []string{}, IDEExecutables: []string{}, Signals: []Signal{}, Version: "unknown", Running: "unknown", Authentication: "unknown"}
		if env.Home != "" {
			p := filepath.Join(env.Home, t.ConfigDirectory)
			if x, err := os.Lstat(p); err == nil && x.IsDir() {
				r.ConfigDirectoryExists = true
				r.Signals = append(r.Signals, Signal{"config_directory", p})
			}
		}
		if t.CLI != "" {
			for _, p := range binaryCandidates(env, t.CLI) {
				if isExecutable(p, env.OS) {
					r.CLIExecutables = append(r.CLIExecutables, p)
					r.Signals = append(r.Signals, Signal{"cli_executable", p})
				}
			}
		}
		idePaths := ideCandidates(env, t.ID)
		// These editor launchers on PATH are evidence, not proof of installation or identity.
		if t.ID == "cursor" || t.ID == "trae" {
			idePaths = append(idePaths, pathCandidates(env, t.ID)...)
		}
		seenIDE := map[string]bool{}
		for _, p := range idePaths {
			if seenIDE[p] {
				continue
			}
			seenIDE[p] = true
			if isExecutable(p, env.OS) {
				r.IDEExecutables = append(r.IDEExecutables, p)
				r.Signals = append(r.Signals, Signal{"ide_executable", p})
			}
		}
		r.InstalledEvidence = len(r.CLIExecutables) > 0 || len(r.IDEExecutables) > 0
		if r.InstalledEvidence && t.CLI != "" {
			r.Running = runningProbe(t.CLI)
		}
		results = append(results, r)
	}
	return results
}

func pathCandidates(env Environment, name string) []string {
	return candidatesIn(pathDirs(env), name, env.OS)
}

func pathDirs(env Environment) []string {
	sep := ":"
	if env.OS == "windows" {
		sep = ";"
	}
	return strings.Split(env.Path, sep)
}

// candidatesIn expands a name against a list of directories, adding Windows
// executable suffixes on that platform.
func candidatesIn(dirs []string, name, goos string) []string {
	names := []string{name}
	if goos == "windows" {
		names = []string{name + ".exe", name + ".cmd", name + ".bat"}
	}
	var paths []string
	seen := map[string]bool{}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		for _, n := range names {
			p := filepath.Join(dir, n)
			if !seen[p] {
				paths = append(paths, p)
				seen[p] = true
			}
		}
	}
	return paths
}

// packageManagerDirs are common global install locations that are often absent
// from PATH in a fresh shell. Adding them broadens detection of CLI tools.
func packageManagerDirs(env Environment) []string {
	if env.Home == "" {
		return nil
	}
	return []string{
		filepath.Join(env.Home, ".local", "bin"),
		filepath.Join(env.Home, ".bun", "bin"),
		filepath.Join(env.Home, "go", "bin"),
		filepath.Join(env.Home, ".cargo", "bin"),
		filepath.Join(env.Home, ".npm-global", "bin"),
	}
}

// binaryCandidates searches PATH and the known package-manager bin directories.
func binaryCandidates(env Environment, name string) []string {
	return candidatesIn(append(pathDirs(env), packageManagerDirs(env)...), name, env.OS)
}

// runningProbe reports whether a process with this name is running. It reads the
// process table only and never executes a candidate. It is best-effort and
// Linux-specific; other systems report unknown.
func runningProbe(name string) string {
	if runtime.GOOS != "linux" || name == "" {
		return "unknown"
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return "unknown"
	}
	count := 0
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "" || e.Name()[0] < '0' || e.Name()[0] > '9' {
			continue
		}
		count++
		if count > 20000 {
			break
		}
		comm, err := os.ReadFile(filepath.Join("/proc", e.Name(), "comm"))
		if err != nil {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(string(comm)), name) {
			return "running"
		}
	}
	return "not-detected"
}

func isExecutable(path, goos string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return goos == "windows" || info.Mode()&0o111 != 0
}

func ideCandidates(e Environment, id string) []string {
	names := map[string]string{"cursor": "Cursor", "kiro": "Kiro", "trae": "Trae", "antigravity": "Antigravity", "zed": "Zed", "warp": "Warp"}
	n := names[id]
	if n == "" {
		return nil
	}
	var p []string
	switch e.OS {
	case "darwin":
		p = append(p, filepath.Join("/Applications", n+".app", "Contents", "MacOS", n))
		if e.Home != "" {
			p = append(p, filepath.Join(e.Home, "Applications", n+".app", "Contents", "MacOS", n))
		}
	case "linux":
		p = append(p, filepath.Join("/opt", n, strings.ToLower(n)), filepath.Join("/usr/bin", strings.ToLower(n)))
	case "windows":
		if e.LocalAppData != "" {
			p = append(p, filepath.Join(e.LocalAppData, "Programs", n, n+".exe"))
		}
		if e.ProgramFiles != "" {
			p = append(p, filepath.Join(e.ProgramFiles, n, n+".exe"))
		}
		// A Start Menu shortcut is recorded evidence, not proof the app is installed.
		if e.ProgramData != "" {
			p = append(p, filepath.Join(e.ProgramData, "Microsoft", "Windows", "Start Menu", "Programs", n))
		}
		if e.AppData != "" {
			p = append(p, filepath.Join(e.AppData, "Microsoft", "Windows", "Start Menu", "Programs", n))
		}
	}
	return p
}
