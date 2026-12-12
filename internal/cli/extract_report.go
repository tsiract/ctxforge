package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	extractpkg "github.com/tsiract/ctxforge/internal/extract"
)

// readFacts loads a previous extract facts file for comparison.
func readFacts(path string) (extractpkg.Facts, error) {
	f, err := os.Open(path)
	if err != nil {
		return extractpkg.Facts{}, err
	}
	data, err := io.ReadAll(io.LimitReader(f, 64<<20+1))
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return extractpkg.Facts{}, fmt.Errorf("read facts: %v", err)
	}
	if len(data) > 64<<20 {
		return extractpkg.Facts{}, fmt.Errorf("facts file exceeds 64 MiB")
	}
	var facts extractpkg.Facts
	if err := json.Unmarshal(data, &facts); err != nil {
		return extractpkg.Facts{}, fmt.Errorf("invalid facts JSON")
	}
	return facts, nil
}

// factsText renders a short human summary of extract facts. It is the
// deterministic counterpart to the JSON output and cites counts only.
func factsText(out io.Writer, f extractpkg.Facts) error {
	fmt.Fprintf(out, "ctxforge extract\n")
	fmt.Fprintf(out, "root: %s\n", f.Root)
	fmt.Fprintf(out, "purpose: %s (%s)\n", f.Purpose.Kind, f.Purpose.Confidence)
	for _, reason := range f.Purpose.Reasons {
		fmt.Fprintf(out, "  reason: %s\n", reason)
	}
	fmt.Fprintf(out, "languages: %s\n", joinCounts(f.Languages))
	fmt.Fprintf(out, "platforms (%d):\n", len(f.Platforms))
	for _, p := range f.Platforms {
		evidence := ""
		if len(p.Evidence) > 0 {
			evidence = " <- " + p.Evidence[0]
		}
		fmt.Fprintf(out, "  - %s (%s, %s)%s\n", p.ID, p.Kind, p.Confidence, evidence)
	}
	fmt.Fprintf(out, "frameworks (%d):\n", len(f.Frameworks))
	for _, fw := range f.Frameworks {
		fmt.Fprintf(out, "  - %s (%s, %s)\n", fw.ID, fw.Ecosystem, fw.Confidence)
	}
	fmt.Fprintf(out, "manifests (%d): %s\n", len(f.Manifests), joinManifests(f.Manifests))
	fmt.Fprintf(out, "dependencies: %d names in %d groups\n", depNameCount(f.Dependencies), len(f.Dependencies))
	fmt.Fprintf(out, "resolved versions: %d %s\n", len(f.Versions), versionSources(f.Versions))
	if len(f.Workspaces) > 0 {
		fmt.Fprintf(out, "workspaces (%d):\n", len(f.Workspaces))
		for _, ws := range f.Workspaces {
			fmt.Fprintf(out, "  - %s (%s) %s\n", ws.Path, ws.Kind, ws.Manifest)
		}
	}
	if len(f.Routes) > 0 {
		fmt.Fprintf(out, "routes (%d):\n", len(f.Routes))
		for _, r := range f.Routes {
			method := r.Method
			if method == "" {
				method = "*"
			}
			fmt.Fprintf(out, "  - %s %s (%s:%d, %s)\n", method, r.Path, r.File, r.Line, r.Framework)
		}
	}
	if f.Git != nil && f.Git.Available {
		fmt.Fprintf(out, "git: branch %s, %d commits, %d authors, %d files recorded\n", f.Git.Branch, f.Git.Commits, f.Git.Authors, len(f.Git.Files))
	}
	fmt.Fprintf(out, "documents: %d; config files: %d; external tool references: %d\n", len(f.Documents), len(f.ConfigFiles), len(f.ExternalTools))
	fmt.Fprintf(out, "totals: %d files, %d bytes, truncated=%t\n", f.Totals.Files, f.Totals.Bytes, f.Totals.Truncated)
	fmt.Fprintf(out, "limitations:\n")
	for _, l := range f.Limitations {
		fmt.Fprintf(out, "  - %s\n", l)
	}
	return nil
}

func joinCounts(counts []extractpkg.Count) string {
	if len(counts) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(counts))
	for _, c := range counts {
		parts = append(parts, fmt.Sprintf("%s %d", c.Name, c.Count))
	}
	return strings.Join(parts, ", ")
}

func joinManifests(manifests []extractpkg.Manifest) string {
	if len(manifests) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(manifests))
	for _, m := range manifests {
		parts = append(parts, fmt.Sprintf("%s (%s)", m.Path, m.Kind))
	}
	return strings.Join(parts, ", ")
}

func depNameCount(deps []extractpkg.Dep) int {
	total := 0
	for _, d := range deps {
		total += len(d.Names)
	}
	return total
}

func versionSources(versions []extractpkg.Version) string {
	if len(versions) == 0 {
		return ""
	}
	seen := map[string]bool{}
	sources := []string{}
	for _, v := range versions {
		if !seen[v.Source] {
			seen[v.Source] = true
			sources = append(sources, v.Source)
		}
	}
	sort.Strings(sources)
	return "from " + strings.Join(sources, ", ")
}

// factsDiff is the change set between a previous facts file and a fresh scan.
type factsDiff struct {
	PlatformsAdded    []string `json:"platforms_added"`
	PlatformsRemoved  []string `json:"platforms_removed"`
	FrameworksAdded   []string `json:"frameworks_added"`
	FrameworksRemoved []string `json:"frameworks_removed"`
	LanguagesAdded    []string `json:"languages_added"`
	LanguagesRemoved  []string `json:"languages_removed"`
	ManifestsAdded    []string `json:"manifests_added"`
	ManifestsRemoved  []string `json:"manifests_removed"`
	VersionsPrevious  int      `json:"versions_previous"`
	VersionsCurrent   int      `json:"versions_current"`
	Changed           bool     `json:"changed"`
}

func diffFacts(prev, cur extractpkg.Facts) factsDiff {
	prevPlatform := set()
	for _, p := range prev.Platforms {
		prevPlatform[p.ID] = struct{}{}
	}
	curPlatform := set()
	for _, p := range cur.Platforms {
		curPlatform[p.ID] = struct{}{}
	}
	prevFramework := set()
	for _, fw := range prev.Frameworks {
		prevFramework[fw.ID] = struct{}{}
	}
	curFramework := set()
	for _, fw := range cur.Frameworks {
		curFramework[fw.ID] = struct{}{}
	}
	prevLang := set()
	for _, l := range prev.Languages {
		prevLang[l.Name] = struct{}{}
	}
	curLang := set()
	for _, l := range cur.Languages {
		curLang[l.Name] = struct{}{}
	}
	prevManifest := set()
	for _, m := range prev.Manifests {
		prevManifest[m.Path] = struct{}{}
	}
	curManifest := set()
	for _, m := range cur.Manifests {
		curManifest[m.Path] = struct{}{}
	}
	d := factsDiff{
		PlatformsAdded:    added(curPlatform, prevPlatform),
		PlatformsRemoved:  added(prevPlatform, curPlatform),
		FrameworksAdded:   added(curFramework, prevFramework),
		FrameworksRemoved: added(prevFramework, curFramework),
		LanguagesAdded:    added(curLang, prevLang),
		LanguagesRemoved:  added(prevLang, curLang),
		ManifestsAdded:    added(curManifest, prevManifest),
		ManifestsRemoved:  added(prevManifest, curManifest),
		VersionsPrevious:  len(prev.Versions),
		VersionsCurrent:   len(cur.Versions),
	}
	d.Changed = len(d.PlatformsAdded)+len(d.PlatformsRemoved)+len(d.FrameworksAdded)+len(d.FrameworksRemoved)+
		len(d.LanguagesAdded)+len(d.LanguagesRemoved)+len(d.ManifestsAdded)+len(d.ManifestsRemoved) > 0
	return d
}

func set() map[string]struct{} { return map[string]struct{}{} }

func added(a, b map[string]struct{}) []string {
	out := []string{}
	for k := range a {
		if _, ok := b[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func diffText(out io.Writer, d factsDiff) {
	fmt.Fprintf(out, "ctxforge extract --diff\n")
	fmt.Fprintf(out, "changed: %t\n", d.Changed)
	line := func(label string, v []string) {
		if len(v) > 0 {
			fmt.Fprintf(out, "%s: %s\n", label, strings.Join(v, ", "))
		}
	}
	line("platforms added", d.PlatformsAdded)
	line("platforms removed", d.PlatformsRemoved)
	line("frameworks added", d.FrameworksAdded)
	line("frameworks removed", d.FrameworksRemoved)
	line("languages added", d.LanguagesAdded)
	line("languages removed", d.LanguagesRemoved)
	line("manifests added", d.ManifestsAdded)
	line("manifests removed", d.ManifestsRemoved)
	fmt.Fprintf(out, "versions: %d -> %d\n", d.VersionsPrevious, d.VersionsCurrent)
}
