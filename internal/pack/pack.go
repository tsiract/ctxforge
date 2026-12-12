// Package pack selects a bounded set of repository files and writes them as one
// context document for an agent. Selection is deterministic and evidence-based:
// it uses paths, sizes and an optional lexical query, never code parsing.
package pack

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tsiract/ctxforge/internal/similar"
)

// Options controls selection.
type Options struct {
	Budget   int    // maximum bytes of selected file contents
	Query    string // optional text used to rank files
	MaxFiles int    // bound on the walk
}

// Selected is one chosen file.
type Selected struct {
	Path  string  `json:"path"`
	Bytes int64   `json:"bytes"`
	Score float64 `json:"score"`
	Why   string  `json:"why"`
}

// Result is the selection and what it left out.
type Result struct {
	Root     string     `json:"root"`
	Files    []Selected `json:"files"`
	Omitted  []string   `json:"omitted"`
	Bytes    int64      `json:"bytes"`
	Estimate int        `json:"estimated_tokens"`
	Budget   int        `json:"budget"`
}

// Build selects files. A query adds lexical relevance; without one, selection
// follows structure: manifests, entry points, documentation, then shallower and
// smaller files.
func Build(root string, opts Options) (Result, error) {
	if opts.Budget <= 0 {
		opts.Budget = 200000
	}
	paths, err := similar.Files(root, opts.MaxFiles)
	if err != nil {
		return Result{}, err
	}
	relevance := map[string]float64{}
	if strings.TrimSpace(opts.Query) != "" {
		ix, err := similar.Build(root, similar.Options{MaxFiles: opts.MaxFiles})
		if err != nil {
			return Result{}, err
		}
		for _, hit := range ix.Query(opts.Query, len(ix.Files)) {
			relevance[hit.Path] = hit.Score
		}
	}
	type candidate struct {
		path  string
		size  int64
		score float64
		why   string
	}
	cands := []candidate{}
	for _, p := range paths {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 1<<20 {
			continue
		}
		if !textLike(p) {
			continue
		}
		score, why := structuralScore(p)
		if r, ok := relevance[p]; ok {
			// A query is a deliberate narrowing: matches lead, then structure fills
			// the rest of the budget.
			score = 30 + 20*r
			why = "query match"
		}
		cands = append(cands, candidate{path: p, size: info.Size(), score: score, why: why})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		if cands[i].size != cands[j].size {
			return cands[i].size < cands[j].size
		}
		return cands[i].path < cands[j].path
	})
	res := Result{Root: root, Files: []Selected{}, Omitted: []string{}, Budget: opts.Budget}
	for _, c := range cands {
		if res.Bytes+int64(len(header(c.path, len(res.Files)+1)))+c.size > int64(opts.Budget) {
			res.Omitted = append(res.Omitted, c.path)
			continue
		}
		res.Files = append(res.Files, Selected{Path: c.path, Bytes: c.size, Score: c.score, Why: c.why})
		res.Bytes += c.size
	}
	res.Estimate = int(res.Bytes / 4)
	return res, nil
}

func header(p string, n int) string {
	return fmt.Sprintf("\n\n## %d. %s\n\n", n, p)
}

// structuralScore ranks a path by what it usually tells a new reader. It is a
// heuristic; the reason is written to the output.
func structuralScore(p string) (float64, string) {
	base := strings.ToLower(path.Base(p))
	lower := strings.ToLower(p)
	depth := strings.Count(p, "/")
	score := 10.0 - float64(depth)*0.6
	why := "structural position"
	switch {
	case base == "readme.md" || base == "readme" || base == "readme.txt":
		return 40, "project documentation"
	case base == "package.json" || base == "go.mod" || base == "cargo.toml" || base == "composer.json" || base == "pyproject.toml" || base == "requirements.txt" || base == "gemfile" || base == "pom.xml" || strings.HasSuffix(base, ".csproj") || base == "build.gradle" || base == "build.gradle.kts" || base == "pubspec.yaml" || base == "package.swift":
		return 35, "dependency manifest"
	case base == "dockerfile" || strings.HasPrefix(base, "docker-compose") || base == "makefile" || base == ".env.example":
		return 28, "build or run entry"
	case strings.Contains(lower, "route") || strings.Contains(lower, "urls.") || base == "main.go" || base == "main.rs" || base == "index.ts" || base == "index.js" || base == "app.ts" || base == "app.py" || base == "manage.py" || base == "artisan" || base == "program.cs" || base == "main.py":
		return 26, "possible entry point or route table"
	case strings.Contains(lower, "schema") || strings.Contains(lower, "migration") || strings.Contains(lower, "model"):
		return 20, "possible data model"
	case strings.Contains(lower, "test") || strings.Contains(lower, "spec"):
		return 12, "possible test"
	}
	if strings.HasPrefix(base, ".") {
		score -= 6
	}
	return score, why
}

func textLike(p string) bool {
	base := path.Base(p)
	if base == "Dockerfile" || base == "Makefile" || base == "Gemfile" || base == "Procfile" {
		return true
	}
	switch strings.ToLower(path.Ext(p)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".pdf", ".zip", ".gz", ".tar", ".jar",
		".so", ".dylib", ".dll", ".exe", ".bin", ".woff", ".woff2", ".ttf", ".mp3", ".mp4",
		".lock", ".lockb", ".sum", ".snap", ".fig", ".sketch", ".psd":
		return false
	}
	return !strings.HasPrefix(base, ".")
}

// Write renders the selection as one Markdown document. File contents come from
// the repository; nothing is executed.
func Write(w io.Writer, root string, res Result) error {
	fmt.Fprintf(w, "# Context pack\n\nRoot: `%s`\n\n", res.Root)
	fmt.Fprintf(w, "Selected %d files, %d bytes, about %d tokens for a budget of %d bytes.\n", len(res.Files), res.Bytes, res.Estimate, res.Budget)
	fmt.Fprintf(w, "Selection is a heuristic based on paths, sizes and an optional query. It is not a list of important code.\n")
	for i, f := range res.Files {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f.Path)))
		if err != nil {
			continue
		}
		fmt.Fprintf(w, "\n## %d. %s\n\nReason: %s. Size: %d bytes.\n\n```\n", i+1, f.Path, f.Why, f.Bytes)
		text := string(data)
		if strings.Contains(text, "```") {
			fmt.Fprint(w, strings.ReplaceAll(text, "```", "'''"))
		} else {
			fmt.Fprint(w, text)
		}
		if !strings.HasSuffix(text, "\n") {
			fmt.Fprint(w, "\n")
		}
		fmt.Fprint(w, "```\n")
	}
	if len(res.Omitted) > 0 {
		fmt.Fprintf(w, "\n## Not selected (%d files)\n\n", len(res.Omitted))
		fmt.Fprint(w, "These files did not fit the budget. They are not unimportant; ask for a narrower query.\n\n")
		for _, p := range res.Omitted {
			fmt.Fprintf(w, "- `%s`\n", p)
		}
	}
	return nil
}
