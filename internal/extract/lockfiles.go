package extract

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

// Version is one dependency version read from a lockfile or a pinned manifest
// entry. A lockfile asserts a resolved version; it is evidence, not proof that
// the package is installed or current.
type Version struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Source  string `json:"source"`
	Kind    string `json:"kind"`
}

// maxVersions bounds the resolved-version list so a large lockfile stays cheap.
const maxVersions = 2000

var lockfileBases = map[string]string{
	"go.sum":              "go.sum",
	"package-lock.json":   "package-lock.json",
	"npm-shrinkwrap.json": "package-lock.json",
	"yarn.lock":           "yarn.lock",
	"pnpm-lock.yaml":      "pnpm-lock.yaml",
	"Cargo.lock":          "Cargo.lock",
	"poetry.lock":         "poetry.lock",
	"composer.lock":       "composer.lock",
	"Gemfile.lock":        "Gemfile.lock",
	"Pipfile.lock":        "Pipfile.lock",
}

// lockfileKind reports the recognised lockfile format for a base file name.
func lockfileKind(base string) string { return lockfileBases[base] }

// parseLockfile reads resolved name and version pairs from a known lockfile. It
// never resolves ranges, hashes or the dependency graph; it records what the
// file states.
func parseLockfile(kind string, data []byte) ([]Version, bool) {
	switch kind {
	case "go.sum":
		return parseGoSum(data)
	case "package-lock.json":
		return parsePackageLock(data)
	case "yarn.lock":
		return parseYarnLock(string(data))
	case "pnpm-lock.yaml":
		return parsePnpmLock(string(data))
	case "Cargo.lock", "poetry.lock":
		return parseTOMLPackages(string(data))
	case "composer.lock":
		return parseComposerLock(data)
	case "Gemfile.lock":
		return parseGemfileLock(string(data))
	case "Pipfile.lock":
		return parsePipfileLock(data)
	}
	return nil, false
}

func capped(versions []Version) ([]Version, bool) {
	if len(versions) > maxVersions {
		return versions[:maxVersions], true
	}
	return versions, false
}

// parseGoSum reads "module version hash" lines, dropping the "/go.mod" suffix
// so a module appears once with its resolved version.
func parseGoSum(data []byte) ([]Version, bool) {
	seen := map[string]bool{}
	out := []Version{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimSuffix(fields[0], "/go.mod")
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, Version{Name: name, Version: fields[1]})
	}
	sortVersions(out)
	v, truncated := capped(out)
	return v, truncated
}

type packageLock struct {
	LockfileVersion int `json:"lockfileVersion"`
	Packages        map[string]struct {
		Version string `json:"version"`
		Name    string `json:"name"`
	} `json:"packages"`
	Dependencies map[string]struct {
		Version string `json:"version"`
	} `json:"dependencies"`
}

// parsePackageLock reads the flat "packages" map of lockfile v2/v3, or the
// nested "dependencies" map of v1. It records the name that follows "node_modules/".
func parsePackageLock(data []byte) ([]Version, bool) {
	var lock packageLock
	if json.Unmarshal(data, &lock) != nil {
		return nil, false
	}
	out := []Version{}
	if len(lock.Packages) > 0 {
		names := make([]string, 0, len(lock.Packages))
		for p := range lock.Packages {
			names = append(names, p)
		}
		sort.Strings(names)
		for _, p := range names {
			entry := lock.Packages[p]
			name := entry.Name
			if name == "" {
				if idx := strings.LastIndex(p, "node_modules/"); idx >= 0 {
					name = p[idx+len("node_modules/"):]
				} else {
					continue
				}
			}
			if entry.Version == "" {
				continue
			}
			out = append(out, Version{Name: name, Version: entry.Version})
		}
	} else {
		names := make([]string, 0, len(lock.Dependencies))
		for p := range lock.Dependencies {
			names = append(names, p)
		}
		sort.Strings(names)
		for _, name := range names {
			if v := lock.Dependencies[name].Version; v != "" {
				out = append(out, Version{Name: name, Version: v})
			}
		}
	}
	v, truncated := capped(out)
	return v, truncated
}

var (
	yarnHeader  = regexp.MustCompile(`^"?((?:@[^"/\s]+/)?[^"@\s][^@\s]*)@[^:]+:?\s*$`)
	yarnVersion = regexp.MustCompile(`^\s+version\s+"?([^"\s]+)"?`)
)

// parseYarnLock reads classic yarn.lock blocks: a header naming one or more
// ranges, then an indented "version" line.
func parseYarnLock(text string) ([]Version, bool) {
	out := []Version{}
	var current string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		if line == "" || line[0] != ' ' {
			if m := yarnHeader.FindStringSubmatch(strings.TrimRight(line, ",")); len(m) == 2 {
				current = m[1]
			} else {
				current = ""
			}
			continue
		}
		if current == "" {
			continue
		}
		if m := yarnVersion.FindStringSubmatch(line); len(m) == 2 {
			out = append(out, Version{Name: current, Version: m[1]})
			current = ""
		}
	}
	sortVersions(out)
	v, truncated := capped(out)
	return v, truncated
}

var (
	pnpmEntry   = regexp.MustCompile(`^\s{2,}((?:@[^/\s]+/)?[^@\s][^@\s]*?)@([^\s:]+):\s*$`)
	pnpmVersion = regexp.MustCompile(`^\s+version:\s*'?([^'\s]+)'?`)
)

// parsePnpmLock reads pnpm-lock.yaml package entries. It covers the common
// "/name@version:" and "name@version:" header forms.
func parsePnpmLock(text string) ([]Version, bool) {
	out := []Version{}
	var current string
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		if m := pnpmEntry.FindStringSubmatch(line); len(m) == 3 {
			name := strings.TrimPrefix(m[1], "/")
			if strings.Contains(name, "@") && !strings.HasPrefix(name, "@") {
				name = name[strings.LastIndex(name, "@")+1:]
			}
			current = name
			out = append(out, Version{Name: name, Version: strings.Trim(m[2], "'")})
			continue
		}
		if current != "" {
			if m := pnpmVersion.FindStringSubmatch(line); len(m) == 2 {
				out[len(out)-1].Version = m[1]
				current = ""
			}
		}
	}
	sortVersions(out)
	v, truncated := capped(out)
	return v, truncated
}

var (
	tomlName    = regexp.MustCompile(`^\s*name\s*=\s*"([^"]+)"`)
	tomlVersion = regexp.MustCompile(`^\s*version\s*=\s*"([^"]+)"`)
)

// parseTOMLPackages reads [[package]] tables used by Cargo.lock and poetry.lock.
func parseTOMLPackages(text string) ([]Version, bool) {
	out := []Version{}
	var name string
	inPackage := false
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[[package]]") {
			name = ""
			inPackage = true
			continue
		}
		if !inPackage {
			continue
		}
		if strings.HasPrefix(trimmed, "[") {
			inPackage = false
			continue
		}
		if m := tomlName.FindStringSubmatch(line); len(m) == 2 {
			name = m[1]
			continue
		}
		if m := tomlVersion.FindStringSubmatch(line); len(m) == 2 && name != "" {
			out = append(out, Version{Name: name, Version: m[1]})
			name = ""
		}
	}
	sortVersions(out)
	v, truncated := capped(out)
	return v, truncated
}

type composerLock struct {
	Packages    []composerPackage `json:"packages"`
	PackagesDev []composerPackage `json:"packages-dev"`
}

type composerPackage struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// parseComposerLock reads resolved package names and versions.
func parseComposerLock(data []byte) ([]Version, bool) {
	var lock composerLock
	if json.Unmarshal(data, &lock) != nil {
		return nil, false
	}
	out := []Version{}
	for _, p := range append(lock.Packages, lock.PackagesDev...) {
		if p.Name != "" && p.Version != "" {
			out = append(out, Version{Name: p.Name, Version: p.Version})
		}
	}
	sortVersions(out)
	v, truncated := capped(out)
	return v, truncated
}

var gemSpec = regexp.MustCompile(`^\s{4}([a-zA-Z0-9_.\-]+)\s+\(([^)]+)\)`)

// parseGemfileLock reads resolved gems under the "specs:" section.
func parseGemfileLock(text string) ([]Version, bool) {
	out := []Version{}
	inSpecs := false
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "  specs:") {
			inSpecs = true
			continue
		}
		if inSpecs && line != "" && line[0] != ' ' {
			inSpecs = false
		}
		if !inSpecs {
			continue
		}
		if m := gemSpec.FindStringSubmatch(line); len(m) == 3 {
			out = append(out, Version{Name: m[1], Version: m[2]})
		}
	}
	sortVersions(out)
	v, truncated := capped(out)
	return v, truncated
}

type pipfileLock struct {
	Default map[string]struct {
		Version string `json:"version"`
	} `json:"default"`
	Develop map[string]struct {
		Version string `json:"version"`
	} `json:"develop"`
}

// parsePipfileLock reads the resolved default and develop package sets.
func parsePipfileLock(data []byte) ([]Version, bool) {
	var lock pipfileLock
	if json.Unmarshal(data, &lock) != nil {
		return nil, false
	}
	out := []Version{}
	appendGroup := func(group map[string]struct {
		Version string `json:"version"`
	},
	) {
		names := make([]string, 0, len(group))
		for n := range group {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			out = append(out, Version{Name: n, Version: strings.TrimPrefix(group[n].Version, "==")})
		}
	}
	appendGroup(lock.Default)
	appendGroup(lock.Develop)
	v, truncated := capped(out)
	return v, truncated
}

// parseRequirementPins reads "name==version" lines from a requirements file.
var requirementPin = regexp.MustCompile(`^([A-Za-z0-9_.\-]+)\s*==\s*([^\s;#]+)`)

func parseRequirementPins(data []byte) []Version {
	out := []Version{}
	for _, raw := range strings.Split(string(data), "\n") {
		raw = strings.TrimSpace(raw)
		if raw == "" || strings.HasPrefix(raw, "#") {
			continue
		}
		if m := requirementPin.FindStringSubmatch(raw); len(m) == 3 {
			out = append(out, Version{Name: m[1], Version: m[2]})
		}
	}
	v, _ := capped(out)
	return v
}

func sortVersions(v []Version) {
	sort.Slice(v, func(i, j int) bool {
		if v[i].Name != v[j].Name {
			return v[i].Name < v[j].Name
		}
		return v[i].Version < v[j].Version
	})
}
