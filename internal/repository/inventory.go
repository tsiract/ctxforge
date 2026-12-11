// Package repository inventories files without executing repository code.
package repository

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// File is an observed filesystem entry. Language is extension recognition, not parsing.
type File struct {
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	SHA256   string `json:"sha256,omitempty"`
	Language string `json:"language,omitempty"`
	Manifest string `json:"manifest,omitempty"`
}
type Git struct {
	Commit string `json:"commit,omitempty"`
	Status string `json:"status"`
}
type Inventory struct {
	SchemaVersion  int      `json:"schema_version"`
	Classification string   `json:"classification"`
	Files          []File   `json:"files"`
	Git            Git      `json:"git"`
	Limitations    []string `json:"limitations"`
}

var languages = map[string]string{".go": "Go", ".ts": "TypeScript", ".tsx": "TypeScript", ".js": "JavaScript", ".jsx": "JavaScript", ".py": "Python", ".rs": "Rust", ".php": "PHP", ".java": "Java"}
var manifests = map[string]string{"go.mod": "Go modules", "package.json": "npm-compatible", "Cargo.toml": "Cargo", "pyproject.toml": "Python", "requirements.txt": "Python", "composer.json": "Composer", "pom.xml": "Maven", "build.gradle": "Gradle", "build.gradle.kts": "Gradle"}

// Scan walks root in lexical order. It skips Git internals and its own output,
// records symlinks without following them, and fails rather than returning partial results.
func Scan(root string) (Inventory, error) {
	info, err := os.Stat(root)
	if err != nil {
		return Inventory{}, fmt.Errorf("inspect root: %w", err)
	}
	if !info.IsDir() {
		return Inventory{}, fmt.Errorf("root is not a directory")
	}
	inv := Inventory{SchemaVersion: 1, Classification: "observed", Files: []File{}, Limitations: []string{"Language labels use file extensions only; no source parsing or semantic analysis is performed.", "Manifests are identified by filename only; dependencies and runtime behavior are not inspected.", "Symlinks are recorded but never followed; .git and root .ai-context are excluded.", "Git commit, when available, is metadata and does not establish the analyzed working tree is clean."}}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() && (d.Name() == ".git" || rel == ".ai-context") {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		f := File{Path: rel}
		if d.Type()&os.ModeSymlink != 0 {
			f.Kind = "symlink"
			inv.Files = append(inv.Files, f)
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			f.Kind = "special"
			inv.Files = append(inv.Files, f)
			return nil
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, copyErr := io.Copy(h, file)
		closeErr := file.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		f.Kind = "file"
		f.SHA256 = hex.EncodeToString(h.Sum(nil))
		f.Language = languages[strings.ToLower(filepath.Ext(path))]
		f.Manifest = manifests[d.Name()]
		inv.Files = append(inv.Files, f)
		return nil
	})
	if err != nil {
		return Inventory{}, fmt.Errorf("scan repository: %w", err)
	}
	sort.Slice(inv.Files, func(i, j int) bool { return inv.Files[i].Path < inv.Files[j].Path })
	inv.Git = gitCommit(root)
	return inv, nil
}

func gitCommit(root string) Git {
	cmd := exec.Command("git", "--no-optional-locks", "-c", "core.fsmonitor=false", "rev-parse", "--verify", "HEAD")
	cmd.Dir = root
	// Ignore inherited Git redirections and user/system config; local config is still read.
	for _, e := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(e), "GIT_") {
			cmd.Env = append(cmd.Env, e)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	if err != nil {
		return Git{Status: "unavailable"}
	}
	commit := strings.TrimSpace(string(out))
	if len(commit) != 40 && len(commit) != 64 {
		return Git{Status: "unavailable"}
	}
	if _, err = hex.DecodeString(commit); err != nil {
		return Git{Status: "unavailable"}
	}
	return Git{Commit: commit, Status: "available"}
}
