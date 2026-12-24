package extract

import (
	"fmt"
	"sort"
	"strings"
)

// Summary renders a short, human-readable view of facts for a terminal. It
// restates the same observed facts as the JSON output; it adds no evidence and
// omits the long per-item lists.
func Summary(f Facts) string {
	var b strings.Builder
	b.WriteString("Context Forge facts\n")
	fmt.Fprintf(&b, "root: %s\n", f.Root)
	fmt.Fprintf(&b, "purpose: %s (%s confidence)\n", f.Purpose.Kind, f.Purpose.Confidence)
	for _, r := range f.Purpose.Reasons {
		fmt.Fprintf(&b, "  - %s\n", r)
	}
	fmt.Fprintf(&b, "languages: %s\n", joinCounts(f.Languages))
	fmt.Fprintf(&b, "platforms: %s\n", joinPlatforms(f.Platforms))
	fmt.Fprintf(&b, "frameworks: %s\n", joinFrameworks(f.Frameworks))
	fmt.Fprintf(&b, "topics: %s\n", joinTopics(f.Topics))
	fmt.Fprintf(&b, "manifests: %d, dependency groups: %d, resolved versions: %d\n", len(f.Manifests), len(f.Dependencies), len(f.Versions))
	fmt.Fprintf(&b, "workspaces: %d, routes: %d, tables: %d\n", len(f.Workspaces), len(f.Routes), len(f.Tables))
	if cols, cons := schemaDetail(f.Tables); cols > 0 || cons > 0 {
		fmt.Fprintf(&b, "declared schema: %d columns, %d constraints\n", cols, cons)
	}
	fmt.Fprintf(&b, "documents: %d, config files: %d, external tools: %d\n", len(f.Documents), len(f.ConfigFiles), len(f.ExternalTools))
	fmt.Fprintf(&b, "files scanned: %d, bytes: %d", f.Totals.Files, f.Totals.Bytes)
	if f.Totals.Truncated {
		b.WriteString(" (truncated)")
	}
	b.WriteString("\n")
	return b.String()
}

func joinOrNone(items []string) string {
	if len(items) == 0 {
		return "none"
	}
	return strings.Join(items, ", ")
}

func joinCounts(items []Count) string {
	out := make([]string, 0, len(items))
	for _, c := range items {
		out = append(out, fmt.Sprintf("%s (%d)", c.Name, c.Count))
	}
	return joinOrNone(out)
}

func joinPlatforms(items []Platform) string {
	out := make([]string, 0, len(items))
	for _, p := range items {
		out = append(out, fmt.Sprintf("%s (%s, %s)", p.ID, p.Kind, p.Confidence))
	}
	return joinOrNone(out)
}

func joinFrameworks(items []Framework) string {
	out := make([]string, 0, len(items))
	for _, fw := range items {
		out = append(out, fw.ID)
	}
	return joinOrNone(out)
}

func joinTopics(items []Topic) string {
	out := []string{}
	for _, t := range items {
		if t.Hits > 0 {
			out = append(out, fmt.Sprintf("%s (%d)", t.Topic, t.Hits))
		}
	}
	return joinOrNone(out)
}

// Change is one category whose membership differs between two facts snapshots.
type Change struct {
	Field   string   `json:"field"`
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
}

// Diff reports how a current facts snapshot differs from an earlier one. Only
// categories whose membership changed are listed; each item is a label that can
// be traced back to the facts file.
type Diff struct {
	PrevRoot string   `json:"prev_root"`
	CurrRoot string   `json:"curr_root"`
	Changes  []Change `json:"changes"`
}

// Compare lists the differences between an earlier facts snapshot and a current
// one. It reports set membership only: it reads no code, invents no change, and
// omits every unchanged category.
func Compare(prev, curr Facts) Diff {
	d := Diff{PrevRoot: prev.Root, CurrRoot: curr.Root, Changes: []Change{}}
	add := func(field string, before, after []string) {
		added, removed := diffSets(before, after)
		if len(added) > 0 || len(removed) > 0 {
			d.Changes = append(d.Changes, Change{Field: field, Added: added, Removed: removed})
		}
	}
	add("languages", countLabels(prev.Languages), countLabels(curr.Languages))
	add("platforms", platformLabels(prev.Platforms), platformLabels(curr.Platforms))
	add("frameworks", frameworkLabels(prev.Frameworks), frameworkLabels(curr.Frameworks))
	add("manifests", manifestLabels(prev.Manifests), manifestLabels(curr.Manifests))
	add("versions", versionLabels(prev.Versions), versionLabels(curr.Versions))
	add("workspaces", workspaceLabels(prev.Workspaces), workspaceLabels(curr.Workspaces))
	add("routes", routeLabels(prev.Routes), routeLabels(curr.Routes))
	add("tables", tableLabels(prev.Tables), tableLabels(curr.Tables))
	add("topics", topicLabels(prev.Topics), topicLabels(curr.Topics))
	add("documents", prev.Documents, curr.Documents)
	add("config_files", prev.ConfigFiles, curr.ConfigFiles)
	add("external_tools", prev.ExternalTools, curr.ExternalTools)
	return d
}

// diffSets returns the labels present only in after (added) and only in before
// (removed), both sorted so the report is stable.
func diffSets(before, after []string) (added, removed []string) {
	inBefore := map[string]bool{}
	for _, x := range before {
		inBefore[x] = true
	}
	inAfter := map[string]bool{}
	for _, x := range after {
		inAfter[x] = true
	}
	added, removed = []string{}, []string{}
	for x := range inAfter {
		if !inBefore[x] {
			added = append(added, x)
		}
	}
	for x := range inBefore {
		if !inAfter[x] {
			removed = append(removed, x)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return added, removed
}

func countLabels(items []Count) []string {
	out := make([]string, 0, len(items))
	for _, c := range items {
		out = append(out, c.Name)
	}
	return out
}

func platformLabels(items []Platform) []string {
	out := make([]string, 0, len(items))
	for _, p := range items {
		out = append(out, p.ID)
	}
	return out
}

func frameworkLabels(items []Framework) []string {
	out := make([]string, 0, len(items))
	for _, fw := range items {
		out = append(out, fw.ID)
	}
	return out
}

func manifestLabels(items []Manifest) []string {
	out := make([]string, 0, len(items))
	for _, m := range items {
		out = append(out, m.Path)
	}
	return out
}

func versionLabels(items []Version) []string {
	out := make([]string, 0, len(items))
	for _, v := range items {
		out = append(out, v.Name+"@"+v.Version)
	}
	return out
}

func workspaceLabels(items []Workspace) []string {
	out := make([]string, 0, len(items))
	for _, w := range items {
		out = append(out, w.Path)
	}
	return out
}

func routeLabels(items []Route) []string {
	out := make([]string, 0, len(items))
	for _, r := range items {
		out = append(out, strings.TrimSpace(r.Method+" "+r.Path))
	}
	return out
}

func tableLabels(items []Table) []string {
	out := make([]string, 0, len(items))
	for _, t := range items {
		out = append(out, t.Name)
	}
	return out
}

// schemaDetail totals the declared columns and constraints across tables.
func schemaDetail(items []Table) (columns, constraints int) {
	for _, t := range items {
		columns += len(t.Columns)
		constraints += len(t.Constraints)
	}
	return columns, constraints
}

func topicLabels(items []Topic) []string {
	out := []string{}
	for _, t := range items {
		if t.Hits > 0 {
			out = append(out, t.Topic)
		}
	}
	return out
}

// RenderDiff formats a Diff as short text for a terminal.
func RenderDiff(d Diff) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Facts diff: %s -> %s\n", d.PrevRoot, d.CurrRoot)
	if len(d.Changes) == 0 {
		b.WriteString("No changes.\n")
		return b.String()
	}
	for _, c := range d.Changes {
		fmt.Fprintf(&b, "%s:\n", c.Field)
		if len(c.Added) > 0 {
			fmt.Fprintf(&b, "  + %s\n", strings.Join(c.Added, ", "))
		}
		if len(c.Removed) > 0 {
			fmt.Fprintf(&b, "  - %s\n", strings.Join(c.Removed, ", "))
		}
	}
	return b.String()
}
