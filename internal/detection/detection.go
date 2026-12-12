// Package detection performs bounded, offline metadata probes; it never executes candidates.
package detection

import (
	"github.com/tsiract/ctxforge/internal/registry"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type Environment struct{ OS, Home, Path, LocalAppData, ProgramFiles string }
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
	return Environment{OS: runtime.GOOS, Home: home, Path: os.Getenv("PATH"), LocalAppData: os.Getenv("LOCALAPPDATA"), ProgramFiles: os.Getenv("ProgramFiles")}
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
			for _, p := range pathCandidates(env, t.CLI) {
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
		results = append(results, r)
	}
	return results
}
func pathCandidates(env Environment, name string) []string {
	sep := ":"
	names := []string{name}
	if env.OS == "windows" {
		sep = ";"
		names = []string{name + ".exe", name + ".cmd", name + ".bat"}
	}
	var paths []string
	seen := map[string]bool{}
	for _, dir := range strings.Split(env.Path, sep) {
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
func isExecutable(path, goos string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return goos == "windows" || info.Mode()&0111 != 0
}
func ideCandidates(e Environment, id string) []string {
	names := map[string]string{"cursor": "Cursor", "kiro": "Kiro", "trae": "Trae"}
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
	}
	return p
}
