package extract

import (
	"encoding/json"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Workspace is one declared unit of a monorepo, resolved from a workspace glob
// (npm, pnpm) or a go.work use directive. It records the unit's manifest and
// the language files beneath it; it is one directory, not a deployable proof.
type Workspace struct {
	Path      string  `json:"path"`
	Kind      string  `json:"kind"`
	Manifest  string  `json:"manifest,omitempty"`
	Languages []Count `json:"languages,omitempty"`
}

// workspacePatterns reads declared workspace globs from the repository root.
func workspacePatterns(root string) []string {
	patterns := []string{}
	if data, err := readLimited(filepath.Join(root, "package.json")); err == nil {
		var m struct {
			Workspaces json.RawMessage `json:"workspaces"`
		}
		if json.Unmarshal(data, &m) == nil && len(m.Workspaces) > 0 {
			var list []string
			if json.Unmarshal(m.Workspaces, &list) == nil {
				patterns = append(patterns, list...)
			} else {
				var obj struct {
					Packages []string `json:"packages"`
				}
				if json.Unmarshal(m.Workspaces, &obj) == nil {
					patterns = append(patterns, obj.Packages...)
				}
			}
		}
	}
	if data, err := readLimited(filepath.Join(root, "pnpm-workspace.yaml")); err == nil {
		inPackages := false
		for _, line := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "packages:") {
				inPackages = true
				continue
			}
			if !inPackages {
				continue
			}
			if strings.HasPrefix(trimmed, "- ") {
				patterns = append(patterns, strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")), "'\""))
			} else if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
				inPackages = false
			}
		}
	}
	if data, err := readLimited(filepath.Join(root, "go.work")); err == nil {
		patterns = append(patterns, goWorkUses(string(data))...)
	}
	return patterns
}

// goWorkUses reads the single-line "use ./x" form and the "use ( ./x ... )" block.
func goWorkUses(text string) []string {
	out := []string{}
	inBlock := false
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(strings.SplitN(line, "//", 2)[0])
		switch {
		case trimmed == "use (":
			inBlock = true
		case inBlock && trimmed == ")":
			inBlock = false
		case inBlock && trimmed != "":
			out = append(out, "./"+strings.TrimPrefix(trimmed, "./"))
		case strings.HasPrefix(trimmed, "use "):
			arg := strings.TrimSpace(strings.TrimPrefix(trimmed, "use "))
			if arg != "" && arg != "(" {
				out = append(out, "./"+strings.TrimPrefix(arg, "./"))
			}
		}
	}
	return out
}

// detectWorkspaces resolves declared globs against the manifests and files that
// were scanned. It lists only units that carry a recognised manifest.
func detectWorkspaces(root string, paths []string, manifests []Manifest) []Workspace {
	patterns := workspacePatterns(root)
	if len(patterns) == 0 {
		return []Workspace{}
	}
	manifestByDir := map[string]Manifest{}
	for _, m := range manifests {
		if m.Kind == "lockfile" {
			continue
		}
		dir := path.Dir(m.Path)
		if dir == "." || dir == "" {
			continue
		}
		if _, ok := manifestByDir[dir]; !ok {
			manifestByDir[dir] = m
		}
	}
	matched := map[string]bool{}
	for dir := range manifestByDir {
		for _, pattern := range patterns {
			if matchWorkspace(pattern, dir) {
				matched[dir] = true
				break
			}
		}
	}
	if len(matched) == 0 {
		return []Workspace{}
	}
	langs := map[string]map[string]int{}
	for _, p := range paths {
		for dir := range matched {
			if strings.HasPrefix(p, dir+"/") {
				if langs[dir] == nil {
					langs[dir] = map[string]int{}
				}
				if name := languageName(strings.ToLower(path.Ext(p))); name != "" {
					langs[dir][name]++
				}
			}
		}
	}
	out := make([]Workspace, 0, len(matched))
	for dir := range matched {
		ws := Workspace{Path: dir, Kind: ecosystemByManifest[manifestByDir[dir].Kind], Manifest: manifestByDir[dir].Path}
		for name, n := range langs[dir] {
			ws.Languages = append(ws.Languages, Count{Name: name, Count: n})
		}
		sort.Slice(ws.Languages, func(i, j int) bool {
			if ws.Languages[i].Count != ws.Languages[j].Count {
				return ws.Languages[i].Count > ws.Languages[j].Count
			}
			return ws.Languages[i].Name < ws.Languages[j].Name
		})
		out = append(out, ws)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// matchWorkspace reports whether a directory satisfies a workspace glob.
func matchWorkspace(pattern, dir string) bool {
	pattern = strings.TrimPrefix(pattern, "./")
	dir = strings.TrimPrefix(dir, "./")
	if pattern == dir {
		return true
	}
	if ok, err := path.Match(pattern, dir); err == nil && ok {
		return true
	}
	return false
}
