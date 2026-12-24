package rewrite

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tsiract/ctxforge/internal/extract"
	"github.com/tsiract/ctxforge/internal/inventory"
)

// A handed-off rewrite never revamps the project it read. Context Forge reads
// the source for facts only and scaffolds the new project into a fresh folder
// under the board directory; every artifact it writes lands there and nowhere
// else. This file owns that output folder and the brief the AI agent reads.

const (
	outDirName   = "out"
	manifestFile = "ctxforge-rewrite.json"
	briefFile    = "BRIEF.md"
)

// Scaffold is the fresh project folder a handed-off rewrite builds into, plus
// the brief the AI agent reads to start. The source project is never touched.
type Scaffold struct {
	Target string   `json:"target"`
	Agent  string   `json:"agent"`
	Dir    string   `json:"dir"`   // absolute output directory
	Rel    string   `json:"rel"`   // path relative to the project root, for display
	Brief  string   `json:"brief"` // absolute path to BRIEF.md
	Files  []string `json:"files"` // files ctxforge wrote into the folder
}

// OutDir returns the new project folder for a target: a fresh directory under
// .ai-context/rewrite/out/<target>. It is built from scratch, never by editing
// the source tree.
func OutDir(root, targetID string) string {
	return filepath.Join(Dir(root), outDirName, targetID)
}

// scaffoldManifest is the machine-readable record of a hand-off, written beside
// the brief so a tool can find what to build without parsing prose.
type scaffoldManifest struct {
	SchemaVersion int      `json:"schema_version"`
	Target        string   `json:"target"`
	Label         string   `json:"label"`
	Language      string   `json:"language"`
	Toolchain     string   `json:"toolchain"`
	Parts         []string `json:"parts"`
	Agent         string   `json:"agent"`
	SourceRoot    string   `json:"source_root"`
	Output        string   `json:"output"`
	Brief         string   `json:"brief"`
	Created       string   `json:"created"`
}

// scaffoldTarget is the target a card's output folder is built from: the curated
// target for a migration, or a minimal synthesized target for a user ticket.
func scaffoldTarget(c Card) Target {
	if t, ok := TargetByID(c.Target); ok {
		return t
	}
	return Target{ID: c.ID, Label: c.Label(), Area: areaOf(c)}
}

// newScaffold creates the output folder for a hand-off and writes the brief and
// the manifest the AI agent works from. It refuses to write outside the output
// folder, so it can never revamp the source.
func newScaffold(root string, f extract.Facts, t Target, agent, reason string) (Scaffold, error) {
	dir := OutDir(root, t.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Scaffold{}, err
	}
	rel := dir
	if r, err := filepath.Rel(root, dir); err == nil && !strings.HasPrefix(r, "..") {
		rel = r
	}
	rel = filepath.ToSlash(rel)
	// The inventory's service decisions travel into the brief so the agent
	// recreating the project honours how each third-party service is replaced.
	inv, _ := inventory.Load(root)
	files := map[string]string{
		briefFile: briefMarkdown(f, t, agent, reason, rel, inv.Entries),
	}
	if data, err := json.MarshalIndent(scaffoldManifest{
		SchemaVersion: 1,
		Target:        t.ID,
		Label:         t.Label,
		Language:      t.Language,
		Toolchain:     t.Toolchain,
		Parts:         t.Parts,
		Agent:         agent,
		SourceRoot:    f.Root,
		Output:        rel,
		Brief:         filepath.ToSlash(filepath.Join(rel, briefFile)),
		Created:       now(),
	}, "", "  "); err == nil {
		files[manifestFile] = string(data) + "\n"
	}
	names := make([]string, 0, len(files))
	for _, name := range []string{briefFile, manifestFile} {
		body, ok := files[name]
		if !ok {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			return Scaffold{}, err
		}
		names = append(names, name)
	}
	return Scaffold{Target: t.ID, Agent: agent, Dir: dir, Rel: rel, Brief: filepath.Join(dir, briefFile), Files: names}, nil
}

// briefMarkdown is the hand-off brief: the rules (recreate, do not revamp), the
// target, and the source facts the recreation must honour. The inventory's
// service decisions are appended when any entry records a note or a replacement.
func briefMarkdown(f extract.Facts, t Target, agent, reason, rel string, entries []inventory.Entry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Recreate this project as %s\n\n", t.Label)
	fmt.Fprintf(&b, "This folder (`%s`) is a fresh, empty project scaffolded by Context Forge.\n", rel)
	b.WriteString("Build the new project here. Do not edit, move or delete anything in the original project.\n\n")

	b.WriteString("## Rules\n\n")
	b.WriteString("- **Recreate, never revamp.** Read the original project for facts only. Every file you write goes in this folder; nothing outside it is changed.\n")
	b.WriteString("- **This folder is the output.** The rewrite produces a new project, not a modified old one.\n")
	b.WriteString("- **Cite evidence.** Label each statement observed, inferred or unknown. Never invent behaviour you did not find the evidence for.\n")
	fmt.Fprintf(&b, "- **Agent:** %s.\n\n", agent)

	b.WriteString("## Target\n\n")
	fmt.Fprintf(&b, "- **Stack:** %s (%s)\n", t.Label, t.Language)
	if t.Toolchain != "" {
		fmt.Fprintf(&b, "- **Toolchain:** %s\n", t.Toolchain)
	}
	if len(t.Parts) > 0 {
		fmt.Fprintf(&b, "- **Parts to recreate:** %s\n", strings.Join(t.Parts, ", "))
	}
	if t.Docs != "" {
		fmt.Fprintf(&b, "- **Docs:** %s\n", t.Docs)
	}
	if reason != "" {
		fmt.Fprintf(&b, "- **Why this target:** %s\n", reason)
	}
	b.WriteString("\n")

	if len(t.Strengths) > 0 {
		b.WriteString("### Why it is more optimized\n\n")
		for _, s := range t.Strengths {
			fmt.Fprintf(&b, "- %s\n", s)
		}
		b.WriteString("\n")
	}

	b.WriteString("## Source facts (read-only, from the original project)\n\n")
	b.WriteString(factLine("Languages", countNames(f.Languages)))
	b.WriteString(factLine("Platforms", platformNames(f.Platforms)))
	b.WriteString(factLine("Manifests", manifestPaths(f.Manifests)))
	if f.Root != "" {
		fmt.Fprintf(&b, "Source root: %s\n", f.Root)
	}
	b.WriteString(serviceDecisions(entries))
	return b.String()
}

// serviceDecisions renders the inventory's per-service decisions for the brief.
// Only an entry with a note or a replacement is listed, so an untouched service
// does not clutter the brief.
func serviceDecisions(entries []inventory.Entry) string {
	var b strings.Builder
	for _, e := range entries {
		note := strings.TrimSpace(e.Note)
		repl := strings.TrimSpace(e.Replacement)
		if note == "" && repl == "" {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("\n## Service decisions (from the inventory)\n\n")
		}
		if repl != "" {
			fmt.Fprintf(&b, "- **%s** -> %s: %s\n", e.Service, repl, note)
		} else {
			fmt.Fprintf(&b, "- **%s**: %s\n", e.Service, note)
		}
	}
	return b.String()
}

func factLine(label string, values []string) string {
	if len(values) == 0 {
		return ""
	}
	return fmt.Sprintf("%s: %s\n", label, strings.Join(values, ", "))
}

func countNames(counts []extract.Count) []string {
	out := make([]string, 0, len(counts))
	for _, c := range counts {
		out = append(out, c.Name)
	}
	return out
}

func platformNames(ps []extract.Platform) []string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.Name)
	}
	return out
}

func manifestPaths(ms []extract.Manifest) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.Path)
	}
	return out
}
