// Package cli provides the command-line interface.
package cli

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/tsiract/ctxforge/internal/agent"
	"github.com/tsiract/ctxforge/internal/config"
	"github.com/tsiract/ctxforge/internal/detection"
	"github.com/tsiract/ctxforge/internal/externalskills"
	extractpkg "github.com/tsiract/ctxforge/internal/extract"
	"github.com/tsiract/ctxforge/internal/githistory"
	"github.com/tsiract/ctxforge/internal/integrations"
	"github.com/tsiract/ctxforge/internal/mcpserver"
	packpkg "github.com/tsiract/ctxforge/internal/pack"
	"github.com/tsiract/ctxforge/internal/questions"
	"github.com/tsiract/ctxforge/internal/registry"
	"github.com/tsiract/ctxforge/internal/rewrite"
	"github.com/tsiract/ctxforge/internal/server"
	setuppkg "github.com/tsiract/ctxforge/internal/setup"
	"github.com/tsiract/ctxforge/internal/similar"
	"github.com/tsiract/ctxforge/internal/skillbundle"
	"github.com/tsiract/ctxforge/internal/store"
	"github.com/tsiract/ctxforge/internal/subagents"
	"github.com/tsiract/ctxforge/skills"

	"github.com/tsiract/ctxforge/internal/freshness"
	"github.com/tsiract/ctxforge/internal/gostructure"
	"github.com/tsiract/ctxforge/internal/rag"
	"github.com/tsiract/ctxforge/internal/repository"
	"github.com/tsiract/ctxforge/internal/retrieval"
	"github.com/tsiract/ctxforge/internal/vector"
)

const help = `Context Forge: reverse-engineering context for AI coding agents

Usage:
  ctxforge version | --version
  ctxforge skill list|inspect|export ...
  ctxforge skills list|inspect|suggest ... [DIRECTORY]
  ctxforge agents list|inspect|detect|install|validate|update|repair|uninstall ...
  ctxforge subagents list|inspect|install ...
  ctxforge integrations list|inspect|install ...
  ctxforge init [--agent NAME] [DIRECTORY]
  ctxforge setup [--agent NAME] [DIRECTORY]
  ctxforge analyze [--agent NAME] [--model MODEL] [--effort LEVEL] [--yes] [DIRECTORY]
  ctxforge questions list|show|add|answer ... [DIRECTORY]
  ctxforge rewrite catalog|suggest|board|plan|add|move|handoff|state|remove ... [DIRECTORY]
  ctxforge extract [--output FILE] [--max-files N] [--tag NAME] [--format json|text] [--diff FILE] [--no-memory] [DIRECTORY]
  ctxforge share-skill [--repo OWNER/REPO] [--format text|url|json] [--submit] [DIRECTORY]
  ctxforge history [--format json|text] [--max-commits N] [DIRECTORY]
  ctxforge search --query TEXT [--limit N] [--cache FILE] [--git] [DIRECTORY]
  ctxforge pack [--output FILE] [--budget N] [--query TEXT] [DIRECTORY]
  ctxforge inventory [--output FILE] [DIRECTORY]
  ctxforge symbols [DIRECTORY]
  ctxforge validate --inventory FILE [DIRECTORY]
  ctxforge prompt show [--tool NAME] [--json] [DIRECTORY]
  ctxforge rag upload --file PATH [--type TYPE] [--id ID] [--source PATH] [--scope ID:ROLE,...] [--ollama URL]
  ctxforge rag jira --key KEY [--scope ID:ROLE,...] [--ollama URL]
  ctxforge rag confluence --id ID [--scope ID:ROLE,...] [--ollama URL]
  ctxforge rag github --ref OWNER/REPO#N [--token TOKEN] [--scope ID:ROLE,...]
  ctxforge rag gitlab --ref GROUP/PROJECT#IID [--token TOKEN] [--scope ID:ROLE,...]
  ctxforge rag trello --card ID [--key KEY] [--token TOKEN] [--scope ID:ROLE,...]
  ctxforge rag query --text TEXT [--roles ROLE,...] [--limit N] [--store FILE] [--ollama URL] [--root DIR]
  ctxforge rag usage [--day YYYY-MM-DD] [--days N] [--json]
  ctxforge rag quota [--store FILE] [--root DIR] [--json]
  ctxforge rag delete (--id ID | --source PATH | --source-prefix PREFIX) [--yes] [--root DIR]
  ctxforge serve [--host HOST] [--port N] [--key KEY] [--store FILE] [DIRECTORY]
  ctxforge mcp [--store FILE] [--api URL] [--ollama URL] [--model NAME] [DIRECTORY]

Init installs the bundled skill in the current project. Analyze launches an agent.
Questions stores the analysis's clarifications under .ai-context/questions/; the
analysis raises them and the user answers them (CLI and the tooling UI share the
same files). Extract reports language-neutral project facts as JSON for the skill to cite.
Setup and Extract also keep a small, path-free memory of what ctxforge observed
under .ai-context/memory.json. Share-skill reads a redacted, generalized finding
from stdin (it is never stored on disk) and turns it into a prefilled GitHub
issue labeled skill-sharing so a missing pattern can be contributed back.
Rewrite plans a migration to an optimized stack: it only offers upgrades over
the detected stack and never proposes a downgrade. It records a Kanban board
under .ai-context/rewrite/ and rewrites no code. Handing a card off to an AI
scaffolds the new project into a fresh folder under .ai-context/rewrite/out/ and
never edits the source project.
Search ranks files by lexical similarity and caches the index locally; --git
nudges the ranking with local history.
Pack writes one bounded context document; it runs no project code.
Inventory emits JSON or creates FILE without overwriting it.
Rag indexes files, tickets and pages for retrieval (local LLM). Ticket
connectors label each item epic/parent/subtask so containers are distinguishable.
Embeddings come from the provider set in ctxforge.config.json ("embedding"):
ollama (the default), Cloudflare Workers AI, Google Gemini, Jina AI, or any
OpenAI-compatible endpoint. A chain may fall back across providers and rotate
(strategy "first" or "round-robin"); rag usage reports the daily ledger.
Serve runs the server: the web UI, the human API, the machine Context API (/v1)
and MCP over HTTP (/mcp) from one process. To develop the tooling UI or build
from source, use the Makefile (make dev, make build); this binary is the
distribution artifact.
Mcp serves the store to an MCP client over stdio, for a client that launches the
process rather than dialling /mcp.
Defaults for host and port come from the served project's optional
ctxforge.config.json; secrets and overrides come from its optional ctxforge.env.
Init writes both when they are missing. Both are gitignored, and a real
environment variable wins.
Skill prints Context Forge's own bundle. Skills lists the third-party skills and
MCP servers Context Forge recommends instead of reimplementing (REA for a
source-less artifact, rust-anything for a Rust migration, Figma, Atlassian,
GitHub, and the Unity, Unreal, Godot and Qt editor MCP servers) and, with
suggest, detects which fit the current project. Skills installs nothing; you
install and authorize each.
Commands send data only to services you configure.
Agent launch may transmit project data; confirmation is required.
`

// version is the semantic fallback reported when the build carries no git
// metadata. buildRef and buildHash are injected at build time with -ldflags so a
// release build reports its branch or tag and the short commit hash, e.g.
// "main-1a2b3c4".
var (
	version   = "0.1.0-dev"
	buildRef  = ""
	buildHash = ""
)

// versionString is what `ctxforge version` and `ctxforge --version` report. It
// prefers the build's git metadata; a plain `go run`/`go test` build has none
// and falls back to the semantic version.
func versionString() string {
	if buildRef == "" && buildHash == "" {
		return version
	}
	ref := buildRef
	if ref == "" || ref == "HEAD" {
		ref = "detached"
	}
	hash := buildHash
	if hash == "" {
		hash = "unknown"
	}
	return ref + "-" + hash
}

func Run(args []string, out, errOut io.Writer) int {
	return RunWithInput(args, strings.NewReader(""), out, errOut)
}

func RunWithInput(args []string, in io.Reader, out, errOut io.Writer) int {
	// Load the optional ctxforge.env first so tracker tokens and OLLAMA_URL are
	// available to every command. Real environment variables win over the file.
	config.LoadEnvFile(".")
	if len(args) == 0 {
		showWelcome(out, in, versionString())
		fmt.Fprint(out, help)
		return 0
	}
	switch args[0] {
	case "help", "--help", "-h":
		fmt.Fprint(out, help)
		return 0
	case "version", "--version":
		if len(args) != 1 {
			fmt.Fprintln(errOut, "version accepts no arguments")
			return 2
		}
		fmt.Fprintln(out, versionString())
		return 0
	case "skill":
		return skillCommand(args[1:], out, errOut)
	case "skills":
		return skillsCommand(args[1:], out, errOut)
	case "agents":
		return agents(args[1:], out, errOut)
	case "subagents":
		return subagentsCommand(args[1:], out, errOut)
	case "integrations":
		return integrationsCommand(args[1:], out, errOut)
	case "init":
		return initSkill(args[1:], in, out, errOut)
	case "setup":
		return setup(args[1:], in, out, errOut)
	case "analyze":
		return launch(args[1:], in, out, errOut)
	case "questions":
		return questionsCommand(args[1:], out, errOut)
	case "rewrite":
		return rewriteCommand(args[1:], out, errOut)
	case "extract":
		return extract(args[1:], out, errOut)
	case "share-skill":
		return shareSkillCommand(args[1:], in, out, errOut)
	case "history":
		return history(args[1:], out, errOut)
	case "search":
		return search(args[1:], out, errOut)
	case "pack":
		return pack(args[1:], out, errOut)
	case "inventory":
		return inventory(args[1:], out, errOut)
	case "symbols":
		return symbols(args[1:], out, errOut)
	case "validate":
		return validate(args[1:], out, errOut)
	case "prompt":
		return promptCommand(args[1:], out, errOut)
	case "rag":
		return ragCommand(args[1:], out, errOut)
	case "serve":
		return serve(args[1:], in, out, errOut)
	case "mcp":
		return mcp(args[1:], in, out, errOut)
	default:
		fmt.Fprintf(errOut, "unsupported command %q; see ctxforge help\n", args[0])
		return 2
	}
}

// writeExclusive creates a new file and refuses to replace an existing one.
func writeExclusive(output string, data []byte, out, errOut io.Writer) int {
	// The caller must explicitly create the parent directory; no existing file is replaced.
	// Refuse symlinks as the final parent, including the standard .ai-context directory.
	parent := filepath.Dir(output)
	info, err := os.Lstat(parent)
	if err != nil {
		fmt.Fprintf(errOut, "output directory: %v\n", err)
		return 1
	}
	if !info.IsDir() {
		fmt.Fprintln(errOut, "output parent must be a real directory, not a symlink")
		return 1
	}
	f, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		fmt.Fprintf(errOut, "create output: %v\n", err)
		return 1
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(output)
		fmt.Fprintf(errOut, "write output: %v\n", errors.Join(writeErr, closeErr))
		return 1
	}
	fmt.Fprintf(out, "Created %s\n", output)
	return 0
}

func extract(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("extract", flag.ContinueOnError)
	flags.SetOutput(errOut)
	output := flags.String("output", "", "create the result at this path (must not already exist)")
	maxFiles := flags.Int("max-files", 20000, "stop after this many files; 0 scans all (large trees cost time)")
	present := true
	tagList := flags.String("tag", "", "comma-separated language or platform tags to match; empty disables checking")
	format := flags.String("format", "json", "output format: json or text")
	diffFile := flags.String("diff", "", "compare against a facts JSON written earlier and report the differences")
	noMemory := flags.Bool("no-memory", false, "do not refresh the local memory of what ctxforge observed")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge extract [--output FILE] [--max-files N] [--tag NAME,...] [--format json|text] [--diff FILE] [--no-memory] [DIRECTORY]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 || *maxFiles < 0 || (*format != "json" && *format != "text") {
		flags.Usage()
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	facts, err := extractpkg.Extract(root, extractpkg.Options{MaxFiles: *maxFiles})
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	// Refresh the local memory of what ctxforge observed. It is auxiliary: a
	// project that was never set up records nothing, and a write failure warns
	// without failing the report.
	if !*noMemory {
		if _, memErr := setuppkg.RecordMemory(root, version, &facts); memErr != nil && !errors.Is(memErr, setuppkg.ErrNoProjectState) {
			fmt.Fprintf(errOut, "memory: %v\n", memErr)
		}
	}
	if *tagList != "" {
		for _, wanted := range strings.Split(*tagList, ",") {
			wanted = strings.TrimSpace(wanted)
			if wanted == "" {
				continue
			}
			if !extractpkg.HasTag(facts, wanted) {
				present = false
				fmt.Fprintf(out, "No evidence for tag %q\n", wanted)
			}
		}
	}
	var diff *extractpkg.Diff
	if *diffFile != "" {
		prevData, readErr := os.ReadFile(*diffFile)
		if readErr != nil {
			fmt.Fprintf(errOut, "read diff file: %v\n", readErr)
			return 1
		}
		var prev extractpkg.Facts
		if jsonErr := json.Unmarshal(prevData, &prev); jsonErr != nil {
			fmt.Fprintf(errOut, "parse diff file: %v\n", jsonErr)
			return 1
		}
		d := extractpkg.Compare(prev, facts)
		diff = &d
	}
	var buf bytes.Buffer
	if *format == "text" {
		if diff != nil {
			fmt.Fprint(&buf, extractpkg.RenderDiff(*diff))
		} else {
			fmt.Fprint(&buf, extractpkg.Summary(facts))
		}
	} else {
		var payload any = facts
		if diff != nil {
			payload = *diff
		}
		data, marshalErr := json.MarshalIndent(payload, "", "  ")
		if marshalErr != nil {
			fmt.Fprintln(errOut, marshalErr)
			return 1
		}
		buf.Write(data)
		buf.WriteByte('\n')
	}
	data := buf.Bytes()
	if *output == "" {
		if _, err = out.Write(data); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		if !present {
			return 1
		}
		return 0
	}
	code := writeExclusive(*output, data, out, errOut)
	if code != 0 {
		return code
	}
	if !present {
		return 1
	}
	return 0
}

// search ranks files by lexical similarity. The index is one local cache file.
func search(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("search", flag.ContinueOnError)
	flags.SetOutput(errOut)
	query := flags.String("query", "", "text to find related files for")
	limit := flags.Int("limit", 10, "maximum hits")
	maxFiles := flags.Int("max-files", 20000, "stop after this many files")
	cache := flags.String("cache", "", "cache file (default .ai-context/cache/similar.json)")
	noCache := flags.Bool("no-cache", false, "do not read or write the index cache")
	gitAware := flags.Bool("git", false, "nudge the ranking with the local Git history (recency); reads the repository only, no network")
	gitWeight := flags.Float64("git-weight", 0.5, "how strongly history nudges the ranking when --git is set (0 disables)")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge search --query TEXT [--limit N] [--max-files N] [--cache FILE] [--no-cache] [--git] [--git-weight F] [DIRECTORY]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if strings.TrimSpace(*query) == "" || *limit <= 0 || *maxFiles < 0 || *gitWeight < 0 || flags.NArg() > 1 {
		flags.Usage()
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	opts := similar.Options{MaxFiles: *maxFiles, Cache: *cache}
	if *noCache {
		opts.Cache = filepath.Join(os.TempDir(), "ctxforge-nocache-"+randomSuffix(), "similar.json")
	}
	ix, err := similar.Build(root, opts)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if !*noCache {
		cachePath := opts.Cache
		if cachePath == "" {
			cachePath = similar.CachePath(root)
		}
		if err = similar.Save(ix, cachePath); err != nil {
			fmt.Fprintf(errOut, "cache not written: %v\n", err)
		}
	}
	// With --git, rank a wider pool so a recently changed file just below the
	// lexical cut can still enter the final list.
	pool := *limit
	if *gitAware {
		if pool = *limit * 4; pool < 50 {
			pool = 50
		}
	}
	hits := ix.Query(*query, pool)
	gitNote := ""
	if *gitAware {
		h, gerr := githistory.Read(root, githistory.Options{})
		switch {
		case gerr != nil:
			fmt.Fprintf(errOut, "git signal skipped: %v\n", gerr)
			gitNote = "requested but the local history could not be read"
		default:
			if w := h.Weights(*gitWeight); w == nil {
				gitNote = "no usable local history; ranking left lexical"
			} else {
				hits = similar.Boost(hits, func(p string) float64 {
					if v, ok := w[p]; ok {
						return v
					}
					return 1
				})
				gitNote = fmt.Sprintf("ranking nudged by recent local changes (git-weight %.2f)", *gitWeight)
			}
		}
		if len(hits) > *limit {
			hits = hits[:*limit]
		}
	}
	if err = emitJSON(out, struct {
		Query      string        `json:"query"`
		Hits       []similar.Hit `json:"hits"`
		Stats      similar.Stats `json:"stats"`
		Method     string        `json:"method"`
		Git        string        `json:"git,omitempty"`
		Limitation string        `json:"limitation"`
	}{*query, hits, ix.Stats, ix.Method, gitNote, "Ranking is lexical (shared words and identifiers) expanded by a built-in synonym lexicon: a query word also matches files that use a related word (for example auth/login). It is a thesaurus, not embeddings, and it does not prove a file is relevant."}); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

func randomSuffix() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "tmp"
	}
	return hex.EncodeToString(b[:])
}

// pack writes one bounded context document for an agent to read.
func pack(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("pack", flag.ContinueOnError)
	flags.SetOutput(errOut)
	output := flags.String("output", "", "create the document at this path (must not already exist)")
	budget := flags.Int("budget", 200000, "maximum bytes of file contents")
	query := flags.String("query", "", "optional text that ranks files by similarity")
	maxFiles := flags.Int("max-files", 20000, "stop after this many files")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge pack [--output FILE] [--budget N] [--query TEXT] [--max-files N] [DIRECTORY]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *budget < 4000 || *maxFiles < 0 || flags.NArg() > 1 {
		flags.Usage()
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	res, err := packpkg.Build(root, packpkg.Options{Budget: *budget, Query: *query, MaxFiles: *maxFiles})
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	var buf strings.Builder
	if err = packpkg.Write(&buf, root, res); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if *output == "" {
		if _, err = io.WriteString(out, buf.String()); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	}
	return writeExclusive(*output, []byte(buf.String()), out, errOut)
}

func inventory(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("inventory", flag.ContinueOnError)
	flags.SetOutput(errOut)
	output := flags.String("output", "", "create JSON inventory at this path (must not already exist)")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge inventory [--output FILE] [DIRECTORY]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 {
		fmt.Fprintln(errOut, "inventory accepts at most one directory")
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	inv, err := repository.Scan(root)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	data, err := json.MarshalIndent(inv, "", "  ")
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	data = append(data, '\n')
	if *output == "" {
		if _, err = out.Write(data); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	}
	return writeExclusive(*output, data, out, errOut)
}

// emitJSON writes a single machine-readable document.
func emitJSON(out io.Writer, value any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}

func symbols(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("symbols", flag.ContinueOnError)
	flags.SetOutput(errOut)
	flags.Usage = func() { fmt.Fprintln(errOut, "Usage: ctxforge symbols [DIRECTORY]") }
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 {
		fmt.Fprintln(errOut, "symbols accepts at most one directory")
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	inv, err := repository.Scan(root)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	report, err := gostructure.Analyze(root, inv)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if err := emitJSON(out, report); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

func validate(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("validate", flag.ContinueOnError)
	flags.SetOutput(errOut)
	inventory := flags.String("inventory", "", "previous inventory JSON file")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge validate --inventory FILE [DIRECTORY]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *inventory == "" || flags.NArg() > 1 {
		flags.Usage()
		return 2
	}
	f, err := os.Open(*inventory)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	data, err := io.ReadAll(io.LimitReader(f, 64<<20+1))
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		fmt.Fprintln(errOut, errors.Join(err, closeErr))
		return 1
	}
	if len(data) > 64<<20 {
		fmt.Fprintln(errOut, "inventory exceeds 64 MiB")
		return 1
	}
	var old repository.Inventory
	if err = json.Unmarshal(data, &old); err != nil {
		fmt.Fprintln(errOut, "invalid inventory JSON")
		return 1
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	current, err := repository.Scan(root)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	result, err := freshness.Compare(old, current)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if err = emitJSON(out, result); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if !result.Fresh {
		return 1
	}
	return 0
}

// Read one byte at a time so prompts do not buffer input intended for the agent.
func question(in io.Reader, out io.Writer, prompt string) (string, error) {
	fmt.Fprint(out, prompt)
	var b [1]byte
	var line strings.Builder
	for line.Len() < 4096 {
		n, err := in.Read(b[:])
		if n > 0 {
			if b[0] == '\n' {
				return strings.TrimSpace(line.String()), nil
			}
			line.WriteByte(b[0])
		}
		if err != nil {
			return "", fmt.Errorf("input ended before response")
		}
		if n == 0 {
			return "", fmt.Errorf("input unavailable")
		}
	}
	return "", fmt.Errorf("response too long")
}

// isInteractive reports whether in is a terminal, so a command that needs a
// secret can prompt instead of blocking on a pipe that will never answer.
func isInteractive(in io.Reader) bool {
	f, ok := in.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// promptSecret reads a secret from a terminal without echoing it. Callers gate
// on isInteractive; a non-terminal falls back to a plain line read so a piped
// run still works, accepting that the fallback cannot hide the echo.
func promptSecret(in io.Reader, out io.Writer, prompt string) (string, error) {
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(out, prompt)
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(out)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	return question(in, out, prompt)
}

func selectAgent(in io.Reader, out io.Writer, choices []agent.Adapter) (agent.Adapter, error) {
	if len(choices) == 0 {
		return agent.Adapter{}, fmt.Errorf("no supported agent CLI found on PATH")
	}
	if a, done, err := selectAgentInteractive(in, out, choices); done {
		return a, err
	}
	// Non-terminal fallback: print the list and read a typed name, so a piped
	// or scripted run still works.
	fmt.Fprintln(out, "Available agents:")
	for _, a := range choices {
		fmt.Fprintf(out, "  %s\n", a.Name)
	}
	name, err := question(in, out, "Agent: ")
	if err != nil {
		return agent.Adapter{}, err
	}
	for _, a := range choices {
		if a.Name == name {
			return a, nil
		}
	}
	return agent.Adapter{}, fmt.Errorf("unsupported selection %q", name)
}

// selectAgentInteractive renders a keyboard-driven list with a highlighted
// cursor (move with the arrow keys or j/k, confirm with Enter), in the spirit of
// a bubbletea select. It returns done=false when in is not a terminal so the
// caller can fall back to a typed answer. The terminal is only put in raw mode
// on this path, so piped input is never swallowed.
func selectAgentInteractive(in io.Reader, out io.Writer, choices []agent.Adapter) (agent.Adapter, bool, error) {
	f, ok := in.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return agent.Adapter{}, false, nil
	}
	fd := int(f.Fd())
	old, err := term.MakeRaw(fd)
	if err != nil {
		return agent.Adapter{}, false, nil
	}
	defer func() { _ = term.Restore(fd, old) }()

	fmt.Fprint(out, "Select an agent (↑/↓ or j/k, Enter):\n")
	fmt.Fprint(out, "\x1b[?25l") // hide the cursor while the list is drawn

	idx := 0
	first := true
	draw := func() {
		if !first {
			// Return to the top of the list before repainting every row.
			fmt.Fprintf(out, "\x1b[%dA", len(choices))
		}
		first = false
		for i, a := range choices {
			marker, color := "  ", ""
			if i == idx {
				marker, color = "> ", "\x1b[36m"
			}
			fmt.Fprintf(out, "\r\x1b[2K%s%s%s\x1b[0m\n", color, marker, a.Name)
		}
	}
	draw()

	for {
		b, err := readByte(in)
		if err != nil {
			fmt.Fprint(out, "\x1b[?25h")
			return agent.Adapter{}, true, err
		}
		switch b {
		case 3: // Ctrl+C aborts the whole command.
			fmt.Fprint(out, "\x1b[?25h")
			return agent.Adapter{}, true, fmt.Errorf("selection cancelled")
		case 0x1b: // Escape: decode an arrow key, ignore anything else.
			// Both encodings are handled: the normal CSI form (ESC [ B) and
			// the application-cursor form (ESC O B) a terminal sends after a
			// program that enabled it. Missing the SS3 form made the arrow
			// keys silently do nothing, so the list looked frozen.
			switch code, ok := escapeFinal(in); {
			case ok && code == 'A' && idx > 0:
				idx--
			case ok && code == 'B' && idx < len(choices)-1:
				idx++
			}
		case 'k', 'K':
			if idx > 0 {
				idx--
			}
		case 'j', 'J':
			if idx < len(choices)-1 {
				idx++
			}
		case '\r', '\n':
			fmt.Fprint(out, "\x1b[?25h")
			return choices[idx], true, nil
		}
		draw()
	}
}

// escapeFinal decodes a terminal escape sequence that begins with ESC and
// returns its final byte, so an arrow key is recognised whether the terminal
// uses the CSI form (ESC [ B) or the application-cursor form (ESC O B), and
// with any parameters in between (for example ESC [ 1 ; 2 B). It reports
// ok=false when the bytes are not a sequence ctxforge understands, so a stray
// key is ignored rather than acted on. It never blocks: a non-escape byte is
// returned as-is.
func escapeFinal(in io.Reader) (byte, bool) {
	b, err := readByte(in)
	if err != nil {
		return 0, false
	}
	if b != '[' && b != 'O' {
		return 0, false
	}
	// Skip parameter and intermediate bytes; the final byte is 0x40..0x7E.
	for i := 0; i < 8; i++ {
		c, err := readByte(in)
		if err != nil {
			return 0, false
		}
		if c >= 0x40 && c <= 0x7E {
			return c, true
		}
	}
	return 0, false
}

// readByte reads exactly one byte, returning an error only when the stream ends
// or truly makes no progress.
func readByte(r io.Reader) (byte, error) {
	var b [1]byte
	n, err := r.Read(b[:])
	if n > 0 {
		return b[0], nil
	}
	if err != nil {
		return 0, err
	}
	return 0, io.ErrNoProgress
}

func initSkill(args []string, in io.Reader, out, errOut io.Writer) int {
	return runSetup("init", args, in, out, errOut)
}

// setup re-runs the preparation steps. It is safe to call repeatedly: it
// refreshes the skill only when missing, creates only missing state, and never
// overwrites files a user has changed.
func setup(args []string, in io.Reader, out, errOut io.Writer) int {
	return runSetup("setup", args, in, out, errOut)
}

func runSetup(verb string, args []string, in io.Reader, out, errOut io.Writer) int {
	flags := flag.NewFlagSet(verb, flag.ContinueOnError)
	flags.SetOutput(errOut)
	name := flags.String("agent", "", "claude, codex, copilot, cursor, trae, or kiro")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 {
		fmt.Fprintf(errOut, "%s accepts at most one directory\n", verb)
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}

	// Resolve the agent: an explicit flag wins, then the previous setup, then a
	// prompt. Reusing the recorded agent keeps a re-run non-interactive.
	var a agent.Adapter
	var ok bool
	if *name != "" {
		a, ok = agent.Find(*name)
		if !ok {
			fmt.Fprintln(errOut, "unsupported agent:", *name)
			return 2
		}
	} else if prev, err := setuppkg.Load(root); err == nil && prev.Agent != "" {
		if a, ok = agent.Find(prev.Agent); ok {
			fmt.Fprintf(out, "Reusing agent %s from the previous setup.\n", a.Name)
		}
	}
	if !ok {
		var err error
		a, err = selectAgent(in, out, agent.All())
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	}

	// The preparation steps live in internal/setup so the CLI and the local
	// server initialize a project identically; only the prompts and the
	// progress printing stay here. The setup ends with a bounded scan of the
	// project, which is silent for a large repository, so say it is working
	// before it starts rather than leaving the terminal looking frozen.
	fmt.Fprintf(out, "Preparing %s (scanning files; a large repository takes longer)...\n", root)
	res, err := setuppkg.Run(root, a, version)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if res.SkillCreated {
		fmt.Fprintf(out, "Installed skill: %s\n", agent.SkillPath(root, a))
	} else {
		fmt.Fprintf(out, "Skill already current: %s\n", agent.SkillPath(root, a))
	}
	if len(res.ConfigFiles) > 0 {
		for _, p := range res.ConfigFiles {
			fmt.Fprintf(out, "Wrote config: %s\n", p)
		}
	} else {
		fmt.Fprintf(out, "Config already present: %s, %s\n", config.FileName, config.EnvFileName)
	}
	fmt.Fprintf(out, "Local state: %s\n", res.StateDir)
	if res.MemoryPath != "" {
		fmt.Fprintf(out, "Memory: %s (contribute findings back with `ctxforge share-skill`)\n", res.MemoryPath)
	}
	if len(res.IntegrationPaths) > 0 {
		for _, p := range res.IntegrationPaths {
			fmt.Fprintf(out, "Installed integration: %s\n", p)
		}
	} else {
		fmt.Fprintf(out, "Integrations already present: %s\n", integrations.Dir(root))
	}
	fmt.Fprintf(out, "Subagent roles: %d files written (%s support)\n", res.Subagents, res.SubagentTarget)
	fmt.Fprintf(out, "%s complete. Re-run `ctxforge setup` any time.\n", verb)
	return 0
}

// history summarizes the local Git history in a bounded way. It reads the
// repository with go-git and never fetches a remote or runs repository code.
func history(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("history", flag.ContinueOnError)
	flags.SetOutput(errOut)
	format := flags.String("format", "json", "output format: json or text")
	output := flags.String("output", "", "write output to FILE instead of stdout")
	maxCommits := flags.Int("max-commits", 2000, "stop after this many commits")
	maxFiles := flags.Int("max-files", 5000, "stop after this many files")
	noCache := flags.Bool("no-cache", false, "do not read or write the cache")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge history [--format json|text] [--output FILE] [--max-commits N] [--max-files N] [--no-cache] [DIRECTORY]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if (*format != "json" && *format != "text") || *maxCommits <= 0 || *maxFiles <= 0 || flags.NArg() > 1 {
		flags.Usage()
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	opts := githistory.Options{MaxCommits: *maxCommits, MaxFiles: *maxFiles}
	if *noCache {
		opts.Cache = filepath.Join(os.TempDir(), "ctxforge-nocache-"+randomSuffix(), "githistory.json")
	}
	h, err := githistory.Read(root, opts)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if !*noCache {
		cachePath := opts.Cache
		if cachePath == "" {
			cachePath = githistory.CachePath(root)
		}
		if err = githistory.Save(h, cachePath); err != nil {
			fmt.Fprintf(errOut, "cache not written: %v\n", err)
		}
	}
	var data []byte
	if *format == "text" {
		var buf strings.Builder
		historyText(&buf, h)
		data = []byte(buf.String())
	} else if data, err = json.MarshalIndent(h, "", "  "); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	} else {
		data = append(data, '\n')
	}
	if *output == "" {
		if _, err = out.Write(data); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	}
	return writeExclusive(*output, data, out, errOut)
}

func historyText(out io.Writer, h *githistory.History) {
	if !h.Available {
		fmt.Fprintf(out, "Git history: unavailable (%s)\n", h.Reason)
		return
	}
	fmt.Fprintf(out, "Git history\n  branch %s at %s\n", h.Branch, shortHash(h.Head))
	fmt.Fprintf(out, "  commits walked: %d, authors: %d, files: %d\n", h.Commits, h.Authors, len(h.Files))
	if h.FirstCommit != "" {
		fmt.Fprintf(out, "  first commit: %s, last commit: %s\n", h.FirstCommit, h.LastCommit)
	}
	if h.Truncated {
		fmt.Fprintln(out, "  (truncated by the configured bounds)")
	}
	for _, f := range h.Files {
		created := f.Created
		if created == "" {
			created = "unknown"
		}
		fmt.Fprintf(out, "  %-8s %s  created=%s modified=%s commits=%d\n", f.Status, f.Path, created, f.Modified, f.Commits)
	}
}

func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

// agentsManage updates a clean managed install, repairs missing files, or
// uninstalls the files this tool wrote and nobody edited.
func agentsManage(op string, args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("agents "+op, flag.ContinueOnError)
	flags.SetOutput(errOut)
	name := flags.String("agent", "", "target identifier")
	scope := flags.String("scope", "project", "project or user")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *name == "" || (*scope != "project" && *scope != "user") || flags.NArg() > 1 || (*scope == "user" && flags.NArg() > 0) {
		fmt.Fprintf(errOut, "Usage: ctxforge agents %s --agent NAME [--scope project|user] [DIRECTORY]\n", op)
		return 2
	}
	a, ok := agent.Find(*name)
	if !ok {
		fmt.Fprintln(errOut, "unknown target")
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	if *scope == "user" {
		var err error
		root, err = os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		t, _ := registry.Find(*name)
		a.Directory = t.UserDirectory
	}
	r := installResult{Target: a.Name, Scope: *scope, Path: agent.SkillPath(root, a)}
	var err error
	switch op {
	case "update":
		r.Status, err = agent.UpdateManaged(root, a, *scope)
	case "repair":
		r.Status, err = agent.RepairManaged(root, a, *scope)
	case "uninstall":
		r.Status, err = agent.UninstallManaged(root, a, *scope)
	}
	if err != nil {
		r.Status = "refused"
		r.Error = err.Error()
	}
	if e := emitJSON(out, r); e != nil {
		fmt.Fprintln(errOut, e)
		return 1
	}
	if err != nil {
		return 1
	}
	return 0
}

func subagentsCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "Usage: ctxforge subagents list | inspect TARGET | install --agent TARGET [--scope project|user] [--main-model M] [--set ROLE=MODEL] [--dry-run] [DIRECTORY]")
		return 2
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return 2
		}
		if err := emitJSON(out, struct {
			SchemaVersion int                 `json:"schema_version"`
			Roles         []subagents.Role    `json:"roles"`
			Targets       []subagents.Support `json:"targets"`
		}{subagents.SchemaVersion, subagents.Roles(), subagents.SupportList()}); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "inspect":
		if len(args) != 2 {
			fmt.Fprintln(errOut, "Usage: ctxforge subagents inspect TARGET")
			return 2
		}
		if err := emitJSON(out, subagents.SupportFor(args[1])); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "install":
		return subagentsInstall(args[1:], out, errOut)
	default:
		fmt.Fprintln(errOut, "unsupported subagents command:", args[0])
		return 2
	}
}

func subagentsInstall(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("subagents install", flag.ContinueOnError)
	flags.SetOutput(errOut)
	name := flags.String("agent", "", "target identifier with documented subagent support")
	scope := flags.String("scope", "project", "project or user")
	mainModel := flags.String("main-model", "", "model for the main agent")
	set := flags.String("set", "", "comma-separated ROLE=MODEL overrides")
	dry := flags.Bool("dry-run", false, "show plan without writing")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *name == "" || (*scope != "project" && *scope != "user") || flags.NArg() > 1 || (*scope == "user" && flags.NArg() > 0) {
		fmt.Fprintln(errOut, "Usage: ctxforge subagents install --agent TARGET [--scope project|user] [--main-model M] [--set ROLE=MODEL] [--dry-run] [DIRECTORY]")
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	cfgRoot := root
	if *scope == "user" {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		cfgRoot = home
	}
	cfg, err := subagents.LoadOrConfig(cfgRoot)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if *mainModel != "" {
		cfg.MainModel = *mainModel
	}
	for _, pair := range strings.Split(*set, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) != 2 {
			fmt.Fprintf(errOut, "invalid --set %q; want ROLE=MODEL\n", pair)
			return 2
		}
		roleID := strings.TrimSpace(parts[0])
		if _, ok := subagents.RoleByID(roleID); !ok {
			fmt.Fprintf(errOut, "unknown role %q\n", roleID)
			return 2
		}
		cfg.Roles[roleID] = subagents.RoleSetting{Model: strings.TrimSpace(parts[1])}
	}
	var results []subagents.Result
	var sup subagents.Support
	if *dry {
		results, sup, err = subagents.Plan(root, *name, *scope, cfg)
	} else {
		results, sup, err = subagents.Install(root, *name, *scope, cfg)
	}
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	status := "installed"
	if *dry {
		status = "planned"
	}
	if err = emitJSON(out, struct {
		Status              string             `json:"status"`
		Target              string             `json:"target"`
		Scope               string             `json:"scope"`
		NativeSubagentFiles bool               `json:"native_subagent_files"`
		Note                string             `json:"note"`
		Files               []subagents.Result `json:"files"`
	}{status, *name, *scope, sup.Native, sup.Note, results}); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

func integrationsCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "Usage: ctxforge integrations list | inspect NAME | install [--name NAMES|all] [--dry-run] [DIRECTORY]")
		return 2
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return 2
		}
		if err := emitJSON(out, struct {
			Host      string                  `json:"host"`
			Schema    int                     `json:"schema_version"`
			Templates []integrations.Template `json:"templates"`
		}{integrations.Host, integrations.SchemaVersion, integrations.Templates()}); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "inspect":
		if len(args) != 2 {
			fmt.Fprintln(errOut, "Usage: ctxforge integrations inspect NAME")
			return 2
		}
		t, ok := integrations.Find(args[1])
		if !ok {
			fmt.Fprintln(errOut, "unknown template")
			return 2
		}
		content, err := integrations.Content(args[1])
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		if err = emitJSON(out, struct {
			Template integrations.Template `json:"template"`
			Workflow json.RawMessage       `json:"workflow"`
		}{t, json.RawMessage(content)}); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "install":
		return integrationsInstall(args[1:], out, errOut)
	default:
		fmt.Fprintln(errOut, "unsupported integrations command:", args[0])
		return 2
	}
}

func integrationsInstall(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("integrations install", flag.ContinueOnError)
	flags.SetOutput(errOut)
	name := flags.String("name", "all", "comma-separated template names, or all")
	dry := flags.Bool("dry-run", false, "show plan without writing")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 {
		fmt.Fprintln(errOut, "Usage: ctxforge integrations install [--name NAMES|all] [--dry-run] [DIRECTORY]")
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	var selected []string
	if strings.TrimSpace(*name) != "" {
		selected = strings.Split(*name, ",")
	}
	var results []integrations.Result
	var err error
	if *dry {
		results, err = integrations.Plan(root, selected)
	} else {
		results, err = integrations.Install(root, selected)
	}
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if err = emitJSON(out, struct {
		Host   string                `json:"host"`
		Dir    string                `json:"directory"`
		DryRun bool                  `json:"dry_run"`
		Files  []integrations.Result `json:"files"`
		Note   string                `json:"note"`
	}{integrations.Host, integrations.Dir(root), *dry, results, "Import each file into n8n, set the project directory and any delivery URL, then review before activating. The templates run ctxforge through the host's command executor, which has shell access on that host."}); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

func launch(args []string, in io.Reader, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("analyze", flag.ContinueOnError)
	flags.SetOutput(errOut)
	name := flags.String("agent", "", "installed CLI: claude, codex, copilot, or kiro")
	model := flags.String("model", "", "agent model ID (default: agent setting)")
	effort := flags.String("effort", "", "reasoning effort, where supported")
	yes := flags.Bool("yes", false, "consent to launching the agent and possible data transmission")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 {
		fmt.Fprintln(errOut, "analyze accepts at most one directory")
		return 2
	}
	var a agent.Adapter
	var ok bool
	var err error
	if *name == "" {
		if *yes {
			fmt.Fprintln(errOut, "--yes requires --agent")
			return 2
		}
		a, err = selectAgent(in, out, agent.Available())
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	} else {
		a, ok = agent.Find(*name)
		if !ok {
			fmt.Fprintln(errOut, "unsupported agent:", *name)
			return 2
		}
	}
	if a.Executable == "" {
		fmt.Fprintln(errOut, agent.InstallHint(a.Name, a.Name))
		return 1
	}
	exe, err := exec.LookPath(a.Executable)
	if err != nil {
		fmt.Fprintln(errOut, agent.InstallHint(a.Name, a.Name))
		return 1
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	if err = agent.Verify(root, a); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if !*yes && *model == "" {
		*model, err = question(in, out, "Model ID (blank for agent default): ")
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	}
	if !*yes && *effort == "" && (a.Name == "claude" || a.Name == "codex") {
		*effort, err = question(in, out, "Effort level (blank for agent default): ")
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	}
	if a.Name == "kiro" || a.Name == "copilot" {
		fmt.Fprintln(out, "Choose reasoning effort in the agent's /model menu if supported.")
	}
	argv, err := agent.Args(a, *model, *effort)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	fmt.Fprintf(out, "Launching %s in %s. The agent may read project files, run tools subject to its permissions, and transmit data to its provider. Review its permissions and costs.\n", a.Name, root)
	if !*yes {
		answer, err := question(in, out, "Proceed? [y/N] ")
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		if !strings.EqualFold(answer, "y") && !strings.EqualFold(answer, "yes") {
			fmt.Fprintln(out, "Cancelled.")
			return 1
		}
	}
	cmd := exec.Command(exe, argv...)
	cmd.Dir = root
	cmd.Stdin = in
	cmd.Stdout = out
	cmd.Stderr = errOut
	if err = cmd.Run(); err != nil {
		fmt.Fprintf(errOut, "agent exited: %v\n", err)
		return 1
	}
	return 0
}

func agents(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "Usage: ctxforge agents list|inspect|detect|install")
		return 2
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return 2
		}
		if err := emitJSON(out, registry.All()); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "inspect":
		if len(args) != 2 {
			fmt.Fprintln(errOut, "Usage: ctxforge agents inspect NAME")
			return 2
		}
		t, ok := registry.Find(args[1])
		if !ok {
			fmt.Fprintln(errOut, "unknown target")
			return 2
		}
		if err := emitJSON(out, t); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "detect":
		if len(args) != 1 {
			fmt.Fprintln(errOut, "Usage: ctxforge agents detect")
			return 2
		}
		if err := emitJSON(out, detection.Detect(detection.Current())); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "install":
		return agentsInstall(args[1:], out, errOut)
	case "validate":
		return agentsValidate(args[1:], out, errOut)
	case "update":
		return agentsManage("update", args[1:], out, errOut)
	case "repair":
		return agentsManage("repair", args[1:], out, errOut)
	case "uninstall":
		return agentsManage("uninstall", args[1:], out, errOut)
	default:
		fmt.Fprintln(errOut, "unsupported agents command:", args[0])
		return 2
	}
}

type installResult struct {
	Target string `json:"target"`
	Scope  string `json:"scope"`
	Path   string `json:"path"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

func agentsInstall(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("agents install", flag.ContinueOnError)
	flags.SetOutput(errOut)
	names := flags.String("agent", "", "comma-separated targets, or all")
	detected := flags.Bool("detected", false, "select targets with detected executable evidence")
	scope := flags.String("scope", "project", "project or user")
	dry := flags.Bool("dry-run", false, "show plan without writing")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 || (*names == "") == (!*detected) || (*scope != "project" && *scope != "user") {
		fmt.Fprintln(errOut, "Usage: ctxforge agents install (--agent NAMES|--detected) [--scope project|user] [--dry-run] [DIRECTORY]")
		return 2
	}
	if *scope == "user" && flags.NArg() != 0 {
		fmt.Fprintln(errOut, "user scope does not accept a project directory")
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	if *scope == "user" {
		var err error
		root, err = os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	}
	selected := map[string]bool{}
	if *detected {
		for _, r := range detection.Detect(detection.Current()) {
			if r.InstalledEvidence {
				selected[r.ID] = true
			}
		}
	} else if *names == "all" {
		for _, t := range registry.All() {
			selected[t.ID] = true
		}
	} else {
		for _, n := range strings.Split(*names, ",") {
			if _, ok := registry.Find(n); !ok {
				fmt.Fprintf(errOut, "unknown target %q\n", n)
				return 2
			}
			selected[n] = true
		}
	}
	if len(selected) == 0 {
		fmt.Fprintln(errOut, "no targets selected; no supported executables detected")
		return 1
	}
	results := []installResult{}
	failed := false
	for _, t := range registry.All() {
		if !selected[t.ID] {
			continue
		}
		a, _ := agent.Find(t.ID)
		if *scope == "user" {
			a.Directory = t.UserDirectory
		}
		r := installResult{Target: t.ID, Scope: *scope, Path: agent.SkillPath(root, a)}
		var err error
		if *dry {
			r.Status, err = agent.Plan(root, a)
		} else {
			r.Status, err = agent.InstallManaged(root, a, *scope)
		}
		if err != nil {
			failed = true
			r.Status = "conflict or error"
			r.Error = err.Error()
		}
		results = append(results, r)
	}
	if err := emitJSON(out, results); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if failed {
		return 1
	}
	return 0
}

func agentsValidate(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("agents validate", flag.ContinueOnError)
	flags.SetOutput(errOut)
	name := flags.String("agent", "", "target identifier")
	scope := flags.String("scope", "project", "project or user")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *name == "" || (*scope != "project" && *scope != "user") || flags.NArg() > 1 || (*scope == "user" && flags.NArg() > 0) {
		fmt.Fprintln(errOut, "Usage: ctxforge agents validate --agent NAME [--scope project|user] [DIRECTORY]")
		return 2
	}
	a, ok := agent.Find(*name)
	if !ok {
		fmt.Fprintln(errOut, "unknown target")
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	if *scope == "user" {
		var err error
		root, err = os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		t, _ := registry.Find(*name)
		a.Directory = t.UserDirectory
	}
	r := installResult{Target: a.Name, Scope: *scope, Path: agent.SkillPath(root, a), Status: "valid managed installation"}
	err := agent.ValidateManaged(root, a, *scope)
	if err != nil {
		r.Status = "invalid or unmanaged"
		r.Error = err.Error()
	}
	if e := emitJSON(out, r); e != nil {
		fmt.Fprintln(errOut, e)
		return 1
	}
	if err != nil {
		return 1
	}
	return 0
}

// questionsCommand manages the clarifications the analysis raises and the user
// answers. Questions live as files under .ai-context/questions/ so the CLI, the
// tooling UI and the agent all read and write the same source of truth. The
// analysis creates questions; only "answer" is a user action.
func questionsCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "Usage: ctxforge questions list | show ID | add --question TEXT [--id ID] ... | answer ID --answer TEXT [DIRECTORY]")
		return 2
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "list":
		flags := flag.NewFlagSet("questions list", flag.ContinueOnError)
		flags.SetOutput(errOut)
		if err := flags.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if flags.NArg() > 1 {
			fmt.Fprintln(errOut, "questions list accepts at most one directory")
			return 2
		}
		root := "."
		if flags.NArg() == 1 {
			root = flags.Arg(0)
		}
		qs, err := questions.List(root)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		if err := emitJSON(out, qs); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "show":
		flags := flag.NewFlagSet("questions show", flag.ContinueOnError)
		flags.SetOutput(errOut)
		if err := flags.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if flags.NArg() < 1 || flags.NArg() > 2 {
			fmt.Fprintln(errOut, "Usage: ctxforge questions show ID [DIRECTORY]")
			return 2
		}
		root := "."
		if flags.NArg() == 2 {
			root = flags.Arg(1)
		}
		q, err := questions.Get(root, flags.Arg(0))
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		if err := emitJSON(out, q); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "add":
		flags := flag.NewFlagSet("questions add", flag.ContinueOnError)
		flags.SetOutput(errOut)
		id := flags.String("id", "", "stable local id (letters, digits, -_. )")
		text := flags.String("question", "", "the exact decision requested")
		why := flags.String("why", "", "why it matters to an independent rebuild")
		priority := flags.String("priority", "optional", "blocking or optional")
		affects := flags.String("affects", "", "affected documents, components or capabilities")
		refs := flags.String("references", "", "evidence ids and inspected paths")
		if err := flags.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if *text == "" || flags.NArg() > 1 {
			fmt.Fprintln(errOut, "Usage: ctxforge questions add --question TEXT [--id ID] [--why TEXT] [--priority blocking|optional] [--affects TEXT] [--references TEXT] [DIRECTORY]")
			return 2
		}
		root := "."
		if flags.NArg() == 1 {
			root = flags.Arg(0)
		}
		q, err := questions.Add(root, questions.Question{
			ID: *id, Question: *text, Why: *why, Priority: *priority, Affects: *affects, References: *refs,
		})
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		fmt.Fprintf(out, "Recorded question %s\n", q.ID)
		return 0
	case "answer":
		flags := flag.NewFlagSet("questions answer", flag.ContinueOnError)
		flags.SetOutput(errOut)
		ans := flags.String("answer", "", "the user's answer")
		respondent := flags.String("respondent", "", "who answered")
		status := flags.String("status", "answered", "answered, unknown, deferred, superseded or resolved")
		if err := flags.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if flags.NArg() < 1 || flags.NArg() > 2 || *ans == "" {
			fmt.Fprintln(errOut, "Usage: ctxforge questions answer ID --answer TEXT [--respondent NAME] [--status answered|unknown|deferred|superseded|resolved] [DIRECTORY]")
			return 2
		}
		root := "."
		if flags.NArg() == 2 {
			root = flags.Arg(1)
		}
		q, err := questions.Answer(root, flags.Arg(0), *ans, *respondent, *status)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		fmt.Fprintf(out, "Answered %s (%s)\n", q.ID, q.Status)
		return 0
	default:
		fmt.Fprintln(errOut, "unsupported questions command:", sub)
		return 2
	}
}

// stringList collects a repeatable string flag, e.g. --image a.png --image b.png.
type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func rewriteCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "Usage: ctxforge rewrite catalog | suggest [DIRECTORY] | board [DIRECTORY] | plan [DIRECTORY] | add --target ID [--note TEXT] [DIRECTORY] | ticket --title TEXT [--area AREA] [--note TEXT] [DIRECTORY] | move --target ID --column ID [DIRECTORY] | pickup [--agent ID] [DIRECTORY] | reopen --target ID --comment TEXT [--image FILE ...] [DIRECTORY] | remove --target ID [DIRECTORY]")
		return 2
	}
	sub, rest := args[0], args[1:]
	// catalog and suggest read facts; board, plan and the mutations read and
	// write the board file. All of them take at most one trailing directory.
	parseRoot := func(name string, flags *flag.FlagSet) (string, int) {
		if err := flags.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return "", 0
			}
			return "", 2
		}
		if flags.NArg() > 1 {
			fmt.Fprintf(errOut, "rewrite %s accepts at most one directory\n", name)
			return "", 2
		}
		if flags.NArg() == 1 {
			return flags.Arg(0), -1
		}
		return ".", -1
	}
	switch sub {
	case "catalog":
		flags := flag.NewFlagSet("rewrite catalog", flag.ContinueOnError)
		flags.SetOutput(errOut)
		if _, code := parseRoot("catalog", flags); code >= 0 {
			return code
		}
		if err := emitJSON(out, rewrite.Catalog()); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "suggest":
		flags := flag.NewFlagSet("rewrite suggest", flag.ContinueOnError)
		flags.SetOutput(errOut)
		root, code := parseRoot("suggest", flags)
		if code >= 0 {
			return code
		}
		facts, err := extractpkg.Extract(root, extractpkg.Options{MaxFiles: 20000})
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		if err := emitJSON(out, rewrite.Suggest(facts)); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "board":
		flags := flag.NewFlagSet("rewrite board", flag.ContinueOnError)
		flags.SetOutput(errOut)
		root, code := parseRoot("board", flags)
		if code >= 0 {
			return code
		}
		b, err := rewrite.Load(root)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		if err := emitJSON(out, b); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "plan":
		flags := flag.NewFlagSet("rewrite plan", flag.ContinueOnError)
		flags.SetOutput(errOut)
		root, code := parseRoot("plan", flags)
		if code >= 0 {
			return code
		}
		b, err := rewrite.Load(root)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		if err := emitJSON(out, rewrite.Plan(b)); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "add":
		flags := flag.NewFlagSet("rewrite add", flag.ContinueOnError)
		flags.SetOutput(errOut)
		target := flags.String("target", "", "catalog target id to add")
		note := flags.String("note", "", "why this target; defaults to the suggestion reason")
		root, code := parseRoot("add", flags)
		if code >= 0 {
			return code
		}
		if *target == "" {
			fmt.Fprintln(errOut, "Usage: ctxforge rewrite add --target ID [--note TEXT] [DIRECTORY]")
			return 2
		}
		facts, err := extractpkg.Extract(root, extractpkg.Options{MaxFiles: 20000})
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		if _, err := rewrite.AddCard(root, facts, *target, *note); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		fmt.Fprintf(out, "Added %s to %s\n", *target, rewrite.ColumnEvaluate)
		return 0
	case "ticket":
		flags := flag.NewFlagSet("rewrite ticket", flag.ContinueOnError)
		flags.SetOutput(errOut)
		title := flags.String("title", "", "ticket title")
		area := flags.String("area", "", "area: backend, data, frontend, mobile, edge or desktop")
		note := flags.String("note", "", "extra detail for the ticket")
		root, code := parseRoot("ticket", flags)
		if code >= 0 {
			return code
		}
		if *title == "" {
			fmt.Fprintln(errOut, "Usage: ctxforge rewrite ticket --title TEXT [--area AREA] [--note TEXT] [DIRECTORY]")
			return 2
		}
		_, id, err := rewrite.AddTicket(root, *title, *area, *note)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		fmt.Fprintf(out, "Created %s in %s\n", id, rewrite.ColumnEvaluate)
		return 0
	case "move":
		flags := flag.NewFlagSet("rewrite move", flag.ContinueOnError)
		flags.SetOutput(errOut)
		target := flags.String("target", "", "target id already on the board")
		column := flags.String("column", "", "destination column id")
		root, code := parseRoot("move", flags)
		if code >= 0 {
			return code
		}
		if *target == "" || *column == "" {
			fmt.Fprintln(errOut, "Usage: ctxforge rewrite move --target ID --column ID [DIRECTORY]")
			return 2
		}
		if _, err := rewrite.MoveCard(root, *target, *column); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		fmt.Fprintf(out, "Moved %s to %s\n", *target, *column)
		return 0
	case "pickup":
		flags := flag.NewFlagSet("rewrite pickup", flag.ContinueOnError)
		flags.SetOutput(errOut)
		agent := flags.String("agent", "", "AI tool the ticket is handed to; recorded on the board")
		root, code := parseRoot("pickup", flags)
		if code >= 0 {
			return code
		}
		// The scheduler's deterministic half: advance every Todo ticket through
		// analysis, implement, verification and — for a front-end ticket — e2e.
		// It is the command an external host (the n8n workflow) schedules.
		board, err := rewrite.Load(root)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		ids := rewrite.TodoIDs(board)
		facts, err := extractpkg.Extract(root, extractpkg.Options{MaxFiles: 20000})
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		results := make([]rewrite.PipelineResult, 0, len(ids))
		for _, id := range ids {
			res, err := rewrite.RunTicket(root, facts, id, *agent)
			if err != nil {
				fmt.Fprintln(errOut, err)
				return 1
			}
			results = append(results, res)
		}
		if err := emitJSON(out, results); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "reopen":
		flags := flag.NewFlagSet("rewrite reopen", flag.ContinueOnError)
		flags.SetOutput(errOut)
		target := flags.String("target", "", "Done ticket to reopen")
		comment := flags.String("comment", "", "what went wrong; required")
		var imagePaths stringList
		flags.Var(&imagePaths, "image", "image file to attach (repeatable)")
		root, code := parseRoot("reopen", flags)
		if code >= 0 {
			return code
		}
		if *target == "" || *comment == "" {
			fmt.Fprintln(errOut, "Usage: ctxforge rewrite reopen --target ID --comment TEXT [--image FILE ...] [DIRECTORY]")
			return 2
		}
		images := make([]rewrite.Attachment, 0, len(imagePaths))
		for _, path := range imagePaths {
			data, err := os.ReadFile(path)
			if err != nil {
				fmt.Fprintln(errOut, err)
				return 1
			}
			images = append(images, rewrite.Attachment{Name: filepath.Base(path), Data: data})
		}
		if _, err := rewrite.ReopenCard(root, *target, *comment, images); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		fmt.Fprintf(out, "Reopened %s into %s\n", *target, rewrite.ColumnDoing)
		return 0
	case "remove":
		flags := flag.NewFlagSet("rewrite remove", flag.ContinueOnError)
		flags.SetOutput(errOut)
		target := flags.String("target", "", "target id already on the board")
		root, code := parseRoot("remove", flags)
		if code >= 0 {
			return code
		}
		if *target == "" {
			fmt.Fprintln(errOut, "Usage: ctxforge rewrite remove --target ID [DIRECTORY]")
			return 2
		}
		if _, err := rewrite.RemoveCard(root, *target); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		fmt.Fprintf(out, "Removed %s\n", *target)
		return 0
	default:
		fmt.Fprintln(errOut, "unsupported rewrite command:", sub)
		return 2
	}
}

func skillCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "Usage: ctxforge skill list | inspect ctxforge-analyze | export --output FILE.zip")
		return 2
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return 2
		}
		if err := emitJSON(out, []string{skillbundle.Slug}); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "inspect":
		if len(args) != 2 || args[1] != skillbundle.Slug {
			fmt.Fprintln(errOut, "Usage: ctxforge skill inspect ctxforge-analyze")
			return 2
		}
		files, err := skills.Files()
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		names := make([]string, 0, len(files))
		for n := range files {
			names = append(names, n)
		}
		sort.Strings(names)
		if err = emitJSON(out, struct {
			Slug  string   `json:"slug"`
			Files []string `json:"files"`
		}{skillbundle.Slug, names}); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "export":
		f := flag.NewFlagSet("skill export", flag.ContinueOnError)
		f.SetOutput(errOut)
		output := f.String("output", "", "new .zip output file")
		if err := f.Parse(args[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if *output == "" || f.NArg() != 0 {
			fmt.Fprintln(errOut, "Usage: ctxforge skill export --output FILE.zip")
			return 2
		}
		sum, err := skillbundle.Write(*output)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		if err = emitJSON(out, struct {
			Slug   string `json:"slug"`
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		}{skillbundle.Slug, *output, sum}); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	default:
		fmt.Fprintln(errOut, "unsupported skill command:", args[0])
		return 2
	}
}

// skillsCommand lists the third-party skills and MCP servers ctxforge can
// recommend instead of reimplementing, and detects which fit a project. It
// installs nothing: the user installs and authorizes each option.
func skillsCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "Usage: ctxforge skills list | inspect ID | suggest [--max-files N] [--text] [DIRECTORY]")
		return 2
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			fmt.Fprintln(errOut, "Usage: ctxforge skills list")
			return 2
		}
		if err := emitJSON(out, externalskills.All()); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "inspect":
		if len(args) != 2 {
			fmt.Fprintln(errOut, "Usage: ctxforge skills inspect ID")
			return 2
		}
		o, ok := externalskills.Find(args[1])
		if !ok {
			fmt.Fprintf(errOut, "unknown skill %q\n", args[1])
			return 2
		}
		if err := emitJSON(out, o); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "suggest":
		flags := flag.NewFlagSet("skills suggest", flag.ContinueOnError)
		flags.SetOutput(errOut)
		maxFiles := flags.Int("max-files", 20000, "stop after this many files")
		asText := flags.Bool("text", false, "print a short text list instead of JSON")
		flags.Usage = func() {
			fmt.Fprintln(errOut, "Usage: ctxforge skills suggest [--max-files N] [--text] [DIRECTORY]")
			flags.PrintDefaults()
		}
		if err := flags.Parse(args[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if flags.NArg() > 1 || *maxFiles < 0 {
			flags.Usage()
			return 2
		}
		root := "."
		if flags.NArg() == 1 {
			root = flags.Arg(0)
		}
		facts, err := extractpkg.Extract(root, extractpkg.Options{MaxFiles: *maxFiles})
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		signals := externalSkillSignals(facts)
		matches := externalskills.Suggest(signals)
		if *asText {
			if len(matches) == 0 {
				fmt.Fprintln(out, "No external skill recommended for this project.")
				return 0
			}
			for _, m := range matches {
				fmt.Fprintf(out, "%s (%s): %s\n", m.Option.ID, m.Option.Kind, m.Option.Purpose)
			}
			return 0
		}
		payload := struct {
			Root    string                 `json:"root"`
			Signals []string               `json:"signals"`
			Matches []externalskills.Match `json:"matches"`
		}{Root: root, Signals: signals, Matches: matches}
		if err := emitJSON(out, payload); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	default:
		fmt.Fprintln(errOut, "unsupported skills command:", args[0])
		return 2
	}
}

// externalSkillSignals turns the deterministic extract facts into the signal
// vocabulary the external-skills catalog matches on. It reads only facts, so it
// never inspects an artifact or contacts a service.
func externalSkillSignals(f extractpkg.Facts) []string {
	set := map[string]bool{}
	add := func(s string) {
		if s != "" {
			set[s] = true
		}
	}
	add(f.Purpose.Kind)
	for _, p := range f.Platforms {
		add(p.ID)
	}
	for _, p := range f.ConfigFiles {
		lower := strings.ToLower(p)
		switch {
		case strings.Contains(lower, ".github"):
			add("github")
		case strings.Contains(lower, ".gitlab"):
			add("gitlab")
		}
	}
	paths := append(append([]string{}, f.ExternalTools...), f.Documents...)
	for _, p := range paths {
		lower := strings.ToLower(p)
		switch {
		case strings.Contains(lower, "figma") || strings.HasSuffix(lower, ".fig"):
			add("figma")
		case strings.Contains(lower, "confluence"):
			add("confluence")
		case strings.Contains(lower, "jira"):
			add("jira")
		case strings.Contains(lower, "trello"):
			add("trello")
		case strings.Contains(lower, "github"):
			add("github")
		}
	}
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// defaultStorePath is the SQLite database shared by the CLI and the dev UI.
func defaultStorePath(root string) string {
	return filepath.Join(root, ".ai-context", "ctxforge.db")
}

// qdrantAPIKey reads the optional Qdrant API key from the environment. It is a
// secret, so it lives in ctxforge.env (loaded earlier) rather than in
// ctxforge.config.json.
func qdrantAPIKey() string {
	return strings.TrimSpace(os.Getenv("CTXFORGE_QDRANT_API_KEY"))
}

// openVectorStore builds the optional Qdrant-backed vector store from the
// project configuration. It returns nil when Qdrant is disabled, so the caller
// keeps the built-in SQLite brute-force path.
func openVectorStore(qc config.Qdrant) (vector.Store, error) {
	if !qc.Enabled {
		return nil, nil
	}
	return vector.NewQdrant(vector.QdrantConfig{
		Host:   qc.Host,
		Port:   qc.Port,
		APIKey: qdrantAPIKey(),
		UseTLS: qc.TLS,
	})
}

// openRAG resolves the shared store and a pipeline for the local RAG commands.
func openRAG(storePath, llmURL string) (*store.Store, *rag.Pipeline, error) {
	if storePath == "" {
		storePath = defaultStorePath(".")
	}
	if llmURL == "" {
		llmURL = os.Getenv("OLLAMA_URL")
	}
	if llmURL == "" {
		llmURL = "http://localhost:11434"
	}
	st, err := store.Open(storePath)
	if err != nil {
		return nil, nil, err
	}
	pipeline, err := ragPipeline(st, llmURL, ".")
	if err != nil {
		_ = st.Close()
		return nil, nil, err
	}
	return st, pipeline, nil
}

// ragPipeline builds the embedding pipeline for a project root: the provider
// chain selected in ctxforge.config.json (with secrets and overrides read from
// the environment), and the open store as the daily usage ledger.
func ragPipeline(st *store.Store, llmURL, root string) (*rag.Pipeline, error) {
	cfg, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	rc, err := routerConfig(cfg.Embedding, st)
	if err != nil {
		return nil, err
	}
	return rag.NewPipelineWithRouter(rc, llmURL)
}

// routerConfig turns the "embedding" configuration block into a router selection
// that carries the open store as the usage ledger.
func routerConfig(e config.Embedding, st *store.Store) (rag.RouterConfig, error) {
	chain, err := embedChain(e)
	if err != nil {
		return rag.RouterConfig{}, err
	}
	return rag.RouterConfig{
		Chain:      chain,
		Strategy:   resolveEmbedStrategy(e),
		Store:      st,
		DailyLimit: e.DailyLimit,
	}, nil
}

// embedChain turns the non-secret "embedding" configuration block into an
// ordered provider chain, filling the secrets and endpoint overrides from the
// environment (ctxforge.env is already loaded). It is the one place the shared
// config and the per-machine secrets are combined, so the CLI, `serve` and
// `mcp` all resolve the same chain.
//
// The primary provider is CTXFORGE_EMBED_PROVIDER when set, else the config's
// provider, else Ollama; its model and base URL honour CTXFORGE_EMBED_MODEL and
// CTXFORGE_EMBED_BASE_URL, then the config, then the provider default. Fallback
// providers use the config's per-provider "models" map and their own defaults.
func embedChain(e config.Embedding) ([]rag.EmbedConfig, error) {
	primary := strings.ToLower(firstNonEmpty(os.Getenv("CTXFORGE_EMBED_PROVIDER"), e.Provider, rag.ProviderOllama))
	providers := []string{primary}
	seen := map[string]bool{primary: true}
	for _, f := range e.Fallback {
		p := strings.ToLower(strings.TrimSpace(f))
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		providers = append(providers, p)
	}
	modelOverride := strings.TrimSpace(os.Getenv("CTXFORGE_EMBED_MODEL"))
	baseOverride := strings.TrimSpace(os.Getenv("CTXFORGE_EMBED_BASE_URL"))
	chain := make([]rag.EmbedConfig, 0, len(providers))
	for i, p := range providers {
		model := firstNonEmpty(e.Models[p], rag.DefaultModel(p))
		base := ""
		if i == 0 {
			model = firstNonEmpty(modelOverride, e.Model, model)
			base = baseOverride
		}
		c := rag.EmbedConfig{
			Provider:  p,
			Model:     model,
			BaseURL:   base,
			APIKey:    embedAPIKey(p),
			AccountID: embedAccountID(p),
		}.Normalize()
		if err := c.Validate(); err != nil {
			return nil, err
		}
		chain = append(chain, c)
	}
	return chain, nil
}

// resolveEmbedStrategy returns the chain strategy, letting the environment
// override the configured one so a one-off run can switch to round-robin.
func resolveEmbedStrategy(e config.Embedding) string {
	if v := strings.TrimSpace(os.Getenv("CTXFORGE_EMBED_STRATEGY")); v != "" {
		switch strings.ToLower(v) {
		case "round-robin", "roundrobin", "round_robin":
			return rag.StrategyRoundRobin
		default:
			return rag.StrategyFirst
		}
	}
	if e.Strategy == rag.StrategyRoundRobin {
		return rag.StrategyRoundRobin
	}
	return rag.StrategyFirst
}

// embedAPIKey resolves the API key for a provider. One CTXFORGE_EMBED_API_KEY
// covers every hosted provider; each provider's conventional variable is the
// fallback. The key is a secret, so it never comes from ctxforge.config.json.
func embedAPIKey(provider string) string {
	if v := strings.TrimSpace(os.Getenv("CTXFORGE_EMBED_API_KEY")); v != "" {
		return v
	}
	switch provider {
	case rag.ProviderGemini:
		return firstNonEmpty(os.Getenv("GEMINI_API_KEY"), os.Getenv("GOOGLE_API_KEY"))
	case rag.ProviderCloudflare:
		return firstNonEmpty(os.Getenv("CLOUDFLARE_API_TOKEN"), os.Getenv("CF_API_TOKEN"))
	case rag.ProviderJina:
		return os.Getenv("JINA_API_KEY")
	case rag.ProviderOpenAI:
		return firstNonEmpty(os.Getenv("OPENAI_API_KEY"), os.Getenv("EMBEDDINGS_API_KEY"))
	default:
		return ""
	}
}

// embedAccountID resolves Cloudflare's account id, which is part of the Workers
// AI request path and is a secret. Any other provider returns "".
func embedAccountID(provider string) string {
	if provider != rag.ProviderCloudflare {
		return ""
	}
	return firstNonEmpty(os.Getenv("CTXFORGE_CF_ACCOUNT_ID"), os.Getenv("CLOUDFLARE_ACCOUNT_ID"))
}

// embedKeyNotice returns a one-line startup warning when the primary embedding
// provider is hosted but has no API key on this machine. The key is what turns
// on dense (semantic) retrieval; without it queries still answer, but from the
// lexical BM25 index. The notice says so and points at the setting, so a user
// who wants the best results knows exactly what to add. It returns "" when
// nothing needs saying — a local primary, or a hosted primary whose key is set.
func embedKeyNotice(chain []rag.EmbedConfig) string {
	if len(chain) == 0 {
		return ""
	}
	primary := chain[0]
	if !primary.IsCloud() || strings.TrimSpace(primary.APIKey) != "" {
		return ""
	}
	return fmt.Sprintf(
		"embedding: primary provider %q has no API key, so it is skipped; retrieval falls back through the chain and, failing that, to the lexical (BM25) index.\n"+
			"  Set CTXFORGE_EMBED_API_KEY in ctxforge.env for dense (semantic) results — see HOWTO.md → \"Embedding providers, models and daily usage\".",
		primary.Provider)
}

func ragCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "Usage: ctxforge rag upload|jira|confluence|github|gitlab|trello|query|sync|delete|usage|quota ...")
		return 2
	}
	switch args[0] {
	case "upload":
		return ragUpload(args[1:], out, errOut)
	case "jira":
		return ragJira(args[1:], out, errOut)
	case "confluence":
		return ragConfluence(args[1:], out, errOut)
	case "github":
		return ragTicket(args[1:], out, errOut, "github")
	case "gitlab":
		return ragTicket(args[1:], out, errOut, "gitlab")
	case "trello":
		return ragTicket(args[1:], out, errOut, "trello")
	case "query":
		return ragQuery(args[1:], out, errOut)
	case "sync":
		return ragSync(args[1:], out, errOut)
	case "delete":
		return ragDelete(args[1:], out, errOut)
	case "usage":
		return ragUsage(args[1:], out, errOut)
	case "quota":
		return ragQuota(args[1:], out, errOut)
	default:
		fmt.Fprintf(errOut, "unsupported rag command %q\n", args[0])
		return 2
	}
}

func ragUpload(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("rag upload", flag.ContinueOnError)
	flags.SetOutput(errOut)
	file := flags.String("file", "", "path to file")
	docType := flags.String("type", "", "text, pdf, or image (auto-detected by default)")
	scopeStr := flags.String("scope", "", "ID:ROLE,ROLE")
	id := flags.String("id", "", "document id (default: the file's base name)")
	source := flags.String("source", "", "source path recorded for provenance (default: the file path)")
	stPath := flags.String("store", "", "SQLite store file (default .ai-context/ctxforge.db)")
	llmURL := flags.String("ollama", "", "Local LLM URL (Ollama-compatible HTTP API)")
	model := flags.String("model", "", "embedding model (default: the configured model)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if strings.TrimSpace(*file) == "" {
		fmt.Fprintln(errOut, "Usage: ctxforge rag upload --file PATH [--type TYPE] [--id ID] [--source PATH] [--scope ID:ROLE,...] [--store FILE] [--ollama URL]")
		return 2
	}
	data, err := os.ReadFile(*file)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	resolved := strings.TrimSpace(*docType)
	if resolved == "" {
		resolved = detectDocType(*file)
	}
	// --id and --source let a caller set a stable, collision-free identity and
	// the real provenance path instead of defaulting to the (often duplicated)
	// base name and the on-disk path they happened to read the file from.
	docID := strings.TrimSpace(*id)
	if docID == "" {
		docID = filepath.Base(*file)
	}
	docSource := strings.TrimSpace(*source)
	if docSource == "" {
		docSource = *file
	}
	doc := &rag.Document{
		ID:     docID,
		Source: docSource,
		Type:   resolved,
		Scope:  parseScope(*scopeStr),
	}
	switch resolved {
	case "image":
		doc.Content = rag.DecodeImageBase64(data)
	case "pdf":
		// ExtractText reads from doc.Source.
	default:
		doc.Content = string(data)
	}
	st, pipeline, err := openRAG(*stPath, *llmURL)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer st.Close()
	// Halt before spending a call when a configured provider has reached its
	// daily guard, so a batch cannot tip a shared free tier over its cap.
	config.LoadEnvFile(".")
	cfg, cfgErr := config.Load(".")
	if cfgErr != nil {
		fmt.Fprintln(errOut, cfgErr)
		return 2
	}
	if qerr := guardEmbeddingQuota(st, cfg.Embedding); qerr != nil {
		fmt.Fprintln(errOut, qerr)
		return 1
	}
	opts := rag.DefaultBuildOptions()
	opts.EmbeddingModel = pipeline.EmbeddingModel()
	if *model != "" {
		opts.EmbeddingModel = *model
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	info, err := pipeline.Persist(ctx, st, doc, opts)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	fmt.Fprintf(out, "Indexed %s (%d chunks)\n", info.ID, info.Chunks)
	return 0
}

func ragJira(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("rag jira", flag.ContinueOnError)
	flags.SetOutput(errOut)
	key := flags.String("key", "", "Jira issue key")
	scopeStr := flags.String("scope", "", "ID:ROLE,ROLE")
	stPath := flags.String("store", "", "SQLite store file (default .ai-context/ctxforge.db)")
	llmURL := flags.String("ollama", "", "Local LLM URL (Ollama-compatible HTTP API)")
	base := flags.String("base-url", os.Getenv("JIRA_BASE_URL"), "Jira base URL")
	email := flags.String("email", os.Getenv("JIRA_EMAIL"), "account email")
	token := flags.String("token", os.Getenv("JIRA_TOKEN"), "API token")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if strings.TrimSpace(*key) == "" || *base == "" || *token == "" {
		fmt.Fprintln(errOut, "Usage: ctxforge rag jira --key KEY [--base-url URL] [--email ADDR] [--token TOKEN] [--scope ID:ROLE,...]")
		fmt.Fprintln(errOut, "Credentials may also come from JIRA_BASE_URL, JIRA_EMAIL and JIRA_TOKEN.")
		return 2
	}
	conn := rag.JiraConnector{BaseURL: *base, Email: *email, APIToken: *token}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	doc, err := conn.FetchIssue(ctx, strings.TrimSpace(*key))
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	doc.Scope = parseScope(*scopeStr)
	st, pipeline, err := openRAG(*stPath, *llmURL)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer st.Close()
	info, err := pipeline.Persist(ctx, st, doc, rag.DefaultBuildOptions())
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	fmt.Fprintf(out, "Indexed Jira issue %s (%d chunks)\n", info.ID, info.Chunks)
	return 0
}

func ragConfluence(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("rag confluence", flag.ContinueOnError)
	flags.SetOutput(errOut)
	id := flags.String("id", "", "Confluence page ID")
	scopeStr := flags.String("scope", "", "ID:ROLE,ROLE")
	stPath := flags.String("store", "", "SQLite store file (default .ai-context/ctxforge.db)")
	llmURL := flags.String("ollama", "", "Local LLM URL (Ollama-compatible HTTP API)")
	base := flags.String("base-url", os.Getenv("CONFLUENCE_BASE_URL"), "Confluence base URL")
	email := flags.String("email", os.Getenv("CONFLUENCE_EMAIL"), "account email")
	token := flags.String("token", os.Getenv("CONFLUENCE_TOKEN"), "API token")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if strings.TrimSpace(*id) == "" || *base == "" || *token == "" {
		fmt.Fprintln(errOut, "Usage: ctxforge rag confluence --id ID [--base-url URL] [--email ADDR] [--token TOKEN] [--scope ID:ROLE,...]")
		fmt.Fprintln(errOut, "Credentials may also come from CONFLUENCE_BASE_URL, CONFLUENCE_EMAIL and CONFLUENCE_TOKEN.")
		return 2
	}
	conn := rag.ConfluenceConnector{BaseURL: *base, Email: *email, APIToken: *token}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	doc, err := conn.FetchPage(ctx, strings.TrimSpace(*id))
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	doc.Scope = parseScope(*scopeStr)
	st, pipeline, err := openRAG(*stPath, *llmURL)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer st.Close()
	info, err := pipeline.Persist(ctx, st, doc, rag.DefaultBuildOptions())
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	fmt.Fprintf(out, "Indexed Confluence page %s (%d chunks)\n", info.ID, info.Chunks)
	return 0
}

// ragTicket fetches one ticket from GitHub, GitLab or Trello, classifies its
// hierarchy position (epic, parent, subtask or task), and indexes it.
func ragTicket(args []string, out, errOut io.Writer, provider string) int {
	flags := flag.NewFlagSet("rag "+provider, flag.ContinueOnError)
	flags.SetOutput(errOut)
	ref := flags.String("ref", "", "ticket ref, e.g. owner/repo#42 or group/project#7")
	card := flags.String("card", "", "Trello card id (trello only)")
	key := flags.String("key", "", "Trello API key (trello only)")
	token := flags.String("token", "", "API token")
	baseURL := flags.String("base-url", "", "API base URL for a self-hosted instance")
	scopeStr := flags.String("scope", "", "ID:ROLE,ROLE")
	stPath := flags.String("store", "", "SQLite store file (default .ai-context/ctxforge.db)")
	llmURL := flags.String("ollama", "", "Local LLM URL (Ollama-compatible HTTP API)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	var doc *rag.Document
	var err error
	switch provider {
	case "github":
		tok := firstNonEmpty(*token, os.Getenv("GITHUB_TOKEN"))
		if strings.TrimSpace(*ref) == "" || tok == "" {
			fmt.Fprintln(errOut, "Usage: ctxforge rag github --ref OWNER/REPO#N [--token TOKEN] [--scope ID:ROLE,...]")
			fmt.Fprintln(errOut, "The token may also come from GITHUB_TOKEN.")
			return 2
		}
		doc, err = rag.GitHubConnector{BaseURL: *baseURL, Token: tok}.FetchIssue(ctx, strings.TrimSpace(*ref))
	case "gitlab":
		tok := firstNonEmpty(*token, os.Getenv("GITLAB_TOKEN"))
		if strings.TrimSpace(*ref) == "" || tok == "" {
			fmt.Fprintln(errOut, "Usage: ctxforge rag gitlab --ref GROUP/PROJECT#IID [--token TOKEN] [--scope ID:ROLE,...]")
			fmt.Fprintln(errOut, "The token may also come from GITLAB_TOKEN.")
			return 2
		}
		doc, err = rag.GitLabConnector{BaseURL: *baseURL, Token: tok}.FetchIssue(ctx, strings.TrimSpace(*ref))
	case "trello":
		k := firstNonEmpty(*key, os.Getenv("TRELLO_KEY"))
		tk := firstNonEmpty(*token, os.Getenv("TRELLO_TOKEN"))
		if strings.TrimSpace(*card) == "" || k == "" || tk == "" {
			fmt.Fprintln(errOut, "Usage: ctxforge rag trello --card ID [--key KEY] [--token TOKEN] [--scope ID:ROLE,...]")
			fmt.Fprintln(errOut, "Credentials may also come from TRELLO_KEY and TRELLO_TOKEN.")
			return 2
		}
		doc, err = rag.TrelloConnector{BaseURL: *baseURL, Key: k, Token: tk}.FetchCard(ctx, strings.TrimSpace(*card))
	default:
		fmt.Fprintln(errOut, "unsupported ticket provider:", provider)
		return 2
	}
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	doc.Scope = parseScope(*scopeStr)
	st, pipeline, err := openRAG(*stPath, *llmURL)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer st.Close()
	info, err := pipeline.Persist(ctx, st, doc, rag.DefaultBuildOptions())
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	fmt.Fprintf(out, "Indexed %s ticket %s (kind=%s, %d chunks)\n", provider, info.ID, doc.Metadata["kind"], info.Chunks)
	return 0
}

// ragQuery answers a query against the project's context. It embeds the query
// through the configured provider chain and then searches the same way the
// server and MCP paths do: hybrid retrieval over the Qdrant vector store when
// one is configured, degrading explicitly to the SQLite brute-force path when
// Qdrant is disabled or unreachable. A degraded answer is reported on stderr so
// a caller never mistakes it for a vector search.
func ragQuery(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("rag query", flag.ContinueOnError)
	flags.SetOutput(errOut)
	text := flags.String("text", "", "query text")
	rolesStr := flags.String("roles", "", "comma-separated user roles")
	limit := flags.Int("limit", 5, "maximum hits")
	stPath := flags.String("store", "", "SQLite store file (default .ai-context/ctxforge.db)")
	llmURL := flags.String("ollama", "", "Local LLM URL (Ollama-compatible HTTP API)")
	model := flags.String("model", "", "embedding model (default: the configured model)")
	root := flags.String("root", ".", "project root holding ctxforge.config.json")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if strings.TrimSpace(*text) == "" || *limit <= 0 {
		fmt.Fprintln(errOut, "Usage: ctxforge rag query --text TEXT [--roles ROLE,...] [--limit N] [--store FILE] [--ollama URL] [--root DIR]")
		return 2
	}
	cfg, err := config.Load(*root)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	config.LoadEnvFile(*root)
	storePath := *stPath
	if storePath == "" {
		storePath = defaultStorePath(*root)
	}
	st, err := store.Open(storePath)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer st.Close()
	llm := *llmURL
	if llm == "" {
		llm = os.Getenv("OLLAMA_URL")
	}
	if llm == "" {
		llm = "http://localhost:11434"
	}
	pipeline, err := ragPipeline(st, llm, *root)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	embedModel := *model
	if embedModel == "" {
		embedModel = pipeline.EmbeddingModel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	vec, err := pipeline.LLM.Embed(ctx, embedModel, *text)
	lexicalOnly := false
	if err != nil {
		// The corpus is already embedded, so only the query embedding failed.
		// Degrade to the lexical index instead of failing the whole query, so a
		// dead or offline embedding provider still yields keyword results.
		fmt.Fprintf(errOut, "query embedding unavailable (%v); answering from the lexical (BM25) index — dense results omitted\n", err)
		vec = nil
		lexicalOnly = true
	}
	vstore, err := openVectorStore(cfg.Qdrant)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if vstore != nil {
		defer vstore.Close()
	}
	searcher := retrieval.NewSearcher(st, vstore, cfg.Retrieval.Pipeline(), func() string { return embedModel })
	// Prime the collection so the query uses the dense index instead of
	// degrading; a failure is reported below and the search falls back.
	unavailable := ""
	if vstore != nil {
		if err := searcher.Ensure(ctx); err != nil {
			unavailable = err.Error()
		}
	}
	hits, degraded, err := searcher.Search(ctx, retrieval.Request{
		Vector: vec,
		Text:   *text,
		Roles:  splitCSV(*rolesStr),
		Limit:  *limit,
	})
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if degraded && !lexicalOnly {
		if unavailable != "" {
			fmt.Fprintln(errOut, "vector store unavailable:", unavailable)
		} else {
			fmt.Fprintln(errOut, "vector store unavailable: answered from the SQLite brute-force path")
		}
	}
	if err := emitJSON(out, hits); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

// ragSync migrates the embeddings already stored in SQLite into the local
// Qdrant collection. It never regenerates an embedding: it copies the existing
// vector, keeps the chunk id, and reuses the deterministic point id, so reruns
// are idempotent and a rerun after an interruption resumes where it stopped.
// The SQLite embeddings are left untouched, so this is safe to roll back.
func ragSync(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("rag sync", flag.ContinueOnError)
	flags.SetOutput(errOut)
	stPath := flags.String("store", "", "SQLite store file (default .ai-context/ctxforge.db)")
	model := flags.String("model", "", "embedding model (default: the stored setting, then nomic-embed-text)")
	batch := flags.Int("batch", 256, "vectors per Qdrant upsert batch")
	maxDocs := flags.Int("max", 0, "stop after N documents; 0 syncs all (resumable)")
	verify := flags.Bool("verify", true, "verify point counts and a sample retrieval afterwards")
	root := flags.String("root", ".", "project root holding ctxforge.config.json")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge rag sync [--store FILE] [--model NAME] [--batch N] [--max N] [--verify=false] [--root DIR]")
		fmt.Fprintln(errOut, "Copies existing SQLite embeddings into the local Qdrant collection; requires qdrant.enabled in ctxforge.config.json.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	cfg, err := config.Load(*root)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	config.LoadEnvFile(*root)
	if !cfg.Qdrant.Enabled {
		fmt.Fprintln(errOut, "Qdrant is disabled: set \"qdrant\": {\"enabled\": true} in ctxforge.config.json")
		return 2
	}
	storePath := *stPath
	if storePath == "" {
		storePath = defaultStorePath(*root)
	}
	st, err := store.Open(storePath)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer st.Close()
	vec, err := openVectorStore(cfg.Qdrant)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer vec.Close()

	modelName := *model
	if modelName == "" {
		if v, kerr := st.GetKV("embeddingModel", ""); kerr == nil && v != "" {
			modelName = v
		}
	}
	if modelName == "" {
		modelName = "nomic-embed-text"
	}
	// Reuse the searcher's collection resolution so the CLI and the server
	// always address the same collection for a given model and dimension.
	searcher := retrieval.NewSearcher(st, vec, cfg.Retrieval.Pipeline(), func() string { return modelName })
	coll, ok := searcher.Collection()
	if !ok {
		fmt.Fprintln(errOut, "No SQLite embeddings found to migrate. Index a document first.")
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	sy := rag.NewSync(st, vec, coll)
	if err := sy.Ensure(ctx); err != nil {
		fmt.Fprintln(errOut, "reach Qdrant: ", err)
		return 1
	}
	report, err := sy.Migrate(ctx, rag.SyncOptions{BatchSize: *batch, MaxDocuments: *maxDocs})
	if report.DurationSecs != "" || report.Scanned > 0 {
		fmt.Fprintf(out, "Synced %d/%d documents, %d points upserted, %d chunks skipped\n",
			report.DocumentsSynced, report.Scanned, report.PointsUpserted, report.SkippedChunks)
		fmt.Fprintf(out, "Collection: %s (dim=%d, model=%s)\n", coll.Name, coll.Dim, coll.Model)
		fmt.Fprintf(out, "SQLite chunks: %d, Qdrant points: %d, duration: %s\n",
			report.SQLiteChunks, report.VectorCount, report.DurationSecs)
	}
	if len(report.Failures) > 0 {
		for _, f := range report.Failures {
			fmt.Fprintln(errOut, "  failed:", f)
		}
	}
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if len(report.Failures) > 0 {
		return 1
	}
	if *verify {
		res, verr := sy.Verify(ctx, 5)
		if verr != nil {
			fmt.Fprintln(errOut, "verify: ", verr)
			return 1
		}
		if !res.Match {
			fmt.Fprintf(errOut, "Verification failed: SQLite has %d chunks but Qdrant has %d points (missed: %v)\n",
				res.SQLiteChunks, res.VectorCount, res.SampleMissed)
			return 1
		}
		fmt.Fprintf(out, "Verified: %d chunks match, sample retrieval ok\n", res.SQLiteChunks)
	}
	return 0
}

// ragDelete removes documents — and their vectors — so retired content stops
// answering queries. It is a dry run unless --yes is given: without it, it prints
// exactly what it would remove and exits. Matching is by explicit --id, or by
// --source / --source-prefix, so a whole retired subtree (e.g. a decommissioned
// service's spec folder) can be dropped in one pass. Deletion regenerates nothing,
// so it spends no embedding calls.
func ragDelete(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("rag delete", flag.ContinueOnError)
	flags.SetOutput(errOut)
	stPath := flags.String("store", "", "SQLite store file (default .ai-context/ctxforge.db)")
	idList := flags.String("id", "", "comma-separated document ids to remove")
	sourceList := flags.String("source", "", "comma-separated exact source paths to remove")
	sourcePrefix := flags.String("source-prefix", "", "remove every document whose source starts with this prefix")
	yes := flags.Bool("yes", false, "apply the deletion (default: print what would be removed)")
	root := flags.String("root", ".", "project root holding ctxforge.config.json")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge rag delete (--id ID | --source PATH | --source-prefix PREFIX) [--yes] [--store FILE] [--root DIR]")
		fmt.Fprintln(errOut, "Removes documents and their Qdrant vectors so retired content stops answering queries; dry run without --yes.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	ids := splitCSV(*idList)
	sources := splitCSV(*sourceList)
	prefix := strings.TrimSpace(*sourcePrefix)
	if len(ids) == 0 && len(sources) == 0 && prefix == "" {
		fmt.Fprintln(errOut, "Usage: ctxforge rag delete (--id ID | --source PATH | --source-prefix PREFIX) [--yes] [--store FILE] [--root DIR]")
		return 2
	}
	cfg, err := config.Load(*root)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	config.LoadEnvFile(*root)
	storePath := *stPath
	if storePath == "" {
		storePath = defaultStorePath(*root)
	}
	st, err := store.Open(storePath)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer st.Close()
	docs, err := st.ListDocuments()
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	idSet := map[string]bool{}
	for _, v := range ids {
		idSet[v] = true
	}
	srcSet := map[string]bool{}
	for _, v := range sources {
		srcSet[v] = true
	}
	var matched []store.DocumentInfo
	for _, d := range docs {
		if idSet[d.ID] || srcSet[d.Source] || (prefix != "" && strings.HasPrefix(d.Source, prefix)) {
			matched = append(matched, d)
		}
	}
	if len(matched) == 0 {
		fmt.Fprintln(out, "No documents matched; nothing to remove.")
		return 0
	}
	if !*yes {
		fmt.Fprintf(out, "Would remove %d document(s) (dry run — pass --yes to apply):\n", len(matched))
		for _, d := range matched {
			fmt.Fprintf(out, "  %s  <-  %s\n", d.ID, d.Source)
		}
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	vec, verr := openVectorStore(cfg.Qdrant)
	if verr != nil {
		fmt.Fprintln(errOut, verr)
		return 1
	}
	if vec == nil {
		// Qdrant is disabled: there is no vector index to clean, so drop the
		// SQLite rows and report that the store held the only copy.
		removed := 0
		for _, d := range matched {
			if derr := st.DeleteDocument(d.ID); derr != nil {
				fmt.Fprintf(errOut, "  failed %s: %v\n", d.ID, derr)
				continue
			}
			removed++
		}
		fmt.Fprintf(out, "Removed %d/%d document(s) from SQLite (Qdrant disabled).\n", removed, len(matched))
		if removed != len(matched) {
			return 1
		}
		return 0
	}
	defer vec.Close()
	// Resolve the same collection the searcher and `rag sync` use, and prime it,
	// so a document's Qdrant points are addressed and can be filtered away.
	modelName := ""
	if v, kerr := st.GetKV("embeddingModel", ""); kerr == nil {
		modelName = v
	}
	if modelName == "" {
		modelName = "nomic-embed-text"
	}
	searcher := retrieval.NewSearcher(st, vec, cfg.Retrieval.Pipeline(), func() string { return modelName })
	coll, ok := searcher.Collection()
	if !ok {
		// No stored embeddings means there are no vectors to clean either; drop
		// the SQLite rows and stop.
		removed := 0
		for _, d := range matched {
			if derr := st.DeleteDocument(d.ID); derr != nil {
				fmt.Fprintf(errOut, "  failed %s: %v\n", d.ID, derr)
				continue
			}
			removed++
		}
		fmt.Fprintf(out, "Removed %d/%d document(s) (no vector collection to clean).\n", removed, len(matched))
		if removed != len(matched) {
			return 1
		}
		return 0
	}
	// DeleteDocument removes the vectors before the SQLite rows, so the index
	// never references content that no longer exists.
	sy := rag.NewSync(st, vec, coll)
	if eerr := sy.Ensure(ctx); eerr != nil {
		fmt.Fprintln(errOut, "reach Qdrant: ", eerr)
		return 1
	}
	removed := 0
	for _, d := range matched {
		if derr := sy.DeleteDocument(ctx, d.ID); derr != nil {
			fmt.Fprintf(errOut, "  failed %s: %v\n", d.ID, derr)
			continue
		}
		removed++
	}
	fmt.Fprintf(out, "Removed %d/%d document(s).\n", removed, len(matched))
	if removed != len(matched) {
		return 1
	}
	return 0
}

// ragUsage reports embedding daily usage. It merges the local ledger — the
// count ctxforge keeps of its own calls, the only figure available for the
// providers that expose no usage API — with the provider's own authoritative
// numbers where they exist (Cloudflare Workers AI).
func ragUsage(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("rag usage", flag.ContinueOnError)
	flags.SetOutput(errOut)
	day := flags.String("day", "", "UTC day YYYY-MM-DD (default: today)")
	days := flags.Int("days", 1, "number of UTC days to report, ending at --day/today")
	stPath := flags.String("store", "", "SQLite store file (default .ai-context/ctxforge.db)")
	root := flags.String("root", ".", "project root holding ctxforge.config.json")
	asJSON := flags.Bool("json", false, "emit the report as JSON")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge rag usage [--day YYYY-MM-DD] [--days N] [--store FILE] [--root DIR] [--json]")
		fmt.Fprintln(errOut, "Shows the local embedding ledger, overlaid with Cloudflare Workers AI's own totals when it is configured.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	end := time.Now().UTC()
	if strings.TrimSpace(*day) != "" {
		parsed, perr := time.Parse("2006-01-02", strings.TrimSpace(*day))
		if perr != nil {
			fmt.Fprintf(errOut, "invalid --day %q (want YYYY-MM-DD)\n", *day)
			return 2
		}
		end = parsed
	}
	if *days < 1 {
		*days = 1
	}
	start := end.AddDate(0, 0, -(*days - 1))

	cfg, err := config.Load(*root)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	config.LoadEnvFile(*root)
	storePath := *stPath
	if storePath == "" {
		storePath = defaultStorePath(*root)
	}
	st, err := store.Open(storePath)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer st.Close()

	report := buildUsageReport(st, cfg.Embedding, start, end)
	if *asJSON {
		if err := emitJSON(out, report); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	}
	printUsageReport(out, report)
	return 0
}

// ragQuota reports, per configured provider, how much of its daily embedding
// allowance is spent and whether ctxforge would halt. It is the read-only view
// of the guard every embedding command enforces: it exits 1 when any provider is
// blocked, so a script (or the ctxforge-embed-run skill) can branch on it.
func ragQuota(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("rag quota", flag.ContinueOnError)
	flags.SetOutput(errOut)
	stPath := flags.String("store", "", "SQLite store file (default .ai-context/ctxforge.db)")
	root := flags.String("root", ".", "project root holding ctxforge.config.json")
	asJSON := flags.Bool("json", false, "emit the status as JSON")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge rag quota [--store FILE] [--root DIR] [--json]")
		fmt.Fprintln(errOut, "Reports each embedding provider's daily allowance and the 95% guard; exits 1 when any provider is blocked.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	cfg, err := config.Load(*root)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	config.LoadEnvFile(*root)
	storePath := *stPath
	if storePath == "" {
		storePath = defaultStorePath(*root)
	}
	st, err := store.Open(storePath)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer st.Close()

	statuses := embeddingQuotaStatuses(st, cfg.Embedding)
	if *asJSON {
		if err := emitJSON(out, statuses); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	} else {
		printQuotaStatuses(out, statuses)
	}
	for _, s := range statuses {
		if s.Blocked {
			return 1
		}
	}
	return 0
}

// guardEmbeddingQuota halts an embedding run when any configured provider has
// reached the daily guard. It returns the first *rag.QuotaError, or nil, so an
// embedding command refuses to start rather than spend past the threshold.
func guardEmbeddingQuota(st *store.Store, emb config.Embedding) error {
	for _, s := range embeddingQuotaStatuses(st, emb) {
		if err := s.Guard(); err != nil {
			return err
		}
	}
	return nil
}

// embeddingQuotaStatuses returns one provider's daily allowance picture for
// every provider in the configured chain, reading the provider's authoritative
// numbers where they exist (Cloudflare) and the local ledger otherwise.
func embeddingQuotaStatuses(st *store.Store, emb config.Embedding) []rag.QuotaStatus {
	chain, err := embedChain(emb)
	if err != nil {
		return nil
	}
	today := time.Now().UTC()
	rep := buildUsageReport(st, emb, today, today)
	byProvider := map[string]rag.UsageStat{}
	if len(rep.Days) > 0 {
		for _, p := range rep.Days[0].Providers {
			byProvider[p.Provider] = p
		}
	}
	out := make([]rag.QuotaStatus, 0, len(chain))
	for _, c := range chain {
		stat, ok := byProvider[c.Provider]
		if !ok {
			stat = rag.UsageStat{Provider: c.Provider, Day: today.Format("2006-01-02"), Source: "local-ledger"}
		}
		out = append(out, rag.QuotaStatusFor(c.Provider, stat, emb.DailyLimit[c.Provider]))
	}
	return out
}

// printQuotaStatuses writes the human-readable `rag quota` table.
func printQuotaStatuses(out io.Writer, statuses []rag.QuotaStatus) {
	fmt.Fprintf(out, "Embedding daily allowance (UTC), guard at %.0f%%\n", rag.QuotaThreshold*100)
	if len(statuses) == 0 {
		fmt.Fprintln(out, "No embedding provider configured.")
		return
	}
	for _, s := range statuses {
		state := "ok"
		switch {
		case s.Blocked:
			state = "HALTED"
		case s.Limit <= 0:
			state = "no cap"
		}
		fmt.Fprintf(out, "  %-11s %s  %-6s  %.0f/%.0f %s (%.1f%%), remaining %.0f %s\n",
			s.Provider, s.Day, state, s.Used, s.Limit, s.Unit, s.Fraction*100, s.Remaining, s.Unit)
	}
}

// usageReport is the machine-readable form of `rag usage`.
type usageReport struct {
	From string     `json:"from"`
	To   string     `json:"to"`
	Days []usageDay `json:"days"`
}

type usageDay struct {
	Day       string          `json:"day"`
	Providers []rag.UsageStat `json:"providers"`
}

// buildUsageReport merges the local ledger with Cloudflare's own totals. The
// ledger is read for the whole inclusive UTC range; Cloudflare's authoritative
// figure, when it is configured and reachable, replaces the ledger entry for
// that provider and day.
func buildUsageReport(st *store.Store, emb config.Embedding, start, end time.Time) usageReport {
	fromStr := start.Format("2006-01-02")
	toStr := end.Format("2006-01-02")
	byDay := map[string]map[string]*rag.UsageStat{}
	var order []string
	ensure := func(day, provider string) *rag.UsageStat {
		m, ok := byDay[day]
		if !ok {
			m = map[string]*rag.UsageStat{}
			byDay[day] = m
			order = append(order, day)
		}
		stat, ok := m[provider]
		if !ok {
			stat = &rag.UsageStat{Provider: provider, Day: day, Source: "local-ledger"}
			m[provider] = stat
		}
		return stat
	}
	if rows, err := st.UsageSince(fromStr, toStr); err == nil {
		for _, row := range rows {
			stat := ensure(row.Day, row.Provider)
			stat.Requests += int64(row.Requests)
			// Keep a local neuron estimate for Cloudflare from our own token
			// ledger. The provider's Analytics API is eventually consistent and
			// lags by minutes, so this is the only *timely* figure the guard can
			// use to stop a fast batch before it crosses the daily allowance.
			if row.Provider == rag.ProviderCloudflare && row.Tokens > 0 {
				stat.Neurons += rag.NeuronsFromTokens(int64(row.Tokens))
			}
			addUsageModel(stat, row.Model, int64(row.Requests), 0)
		}
	}
	if cf, ok := cloudflareForUsage(emb); ok {
		if stats, err := rag.CloudflareUsageRange(context.Background(), cf.BaseURL, cf.AccountID, cf.APIKey, start, end); err == nil {
			for _, s := range stats {
				if strings.TrimSpace(s.Day) == "" {
					continue
				}
				stat := ensure(s.Day, rag.ProviderCloudflare)
				// Never let a lagging provider figure *under-count*: keep the
				// larger of the provider total and the local estimate.
				if stat.Neurons > s.Neurons {
					s.Neurons = stat.Neurons
					s.Source = "local-ledger"
				}
				*stat = s
			}
		}
	}
	sort.Strings(order)
	rep := usageReport{From: fromStr, To: toStr}
	for _, d := range order {
		m := byDay[d]
		provs := make([]rag.UsageStat, 0, len(m))
		for _, p := range m {
			sort.Slice(p.Models, func(i, j int) bool { return p.Models[i].Requests > p.Models[j].Requests })
			provs = append(provs, *p)
		}
		sort.Slice(provs, func(i, j int) bool { return provs[i].Provider < provs[j].Provider })
		rep.Days = append(rep.Days, usageDay{Day: d, Providers: provs})
	}
	return rep
}

// cloudflareForUsage reports the Cloudflare embedding selection when the
// configured chain uses it, so `rag usage` can query the provider's own totals.
func cloudflareForUsage(emb config.Embedding) (rag.EmbedConfig, bool) {
	primary := strings.ToLower(firstNonEmpty(os.Getenv("CTXFORGE_EMBED_PROVIDER"), emb.Provider, rag.ProviderOllama))
	if primary == rag.ProviderCloudflare {
		return rag.EmbedConfig{
			Provider:  rag.ProviderCloudflare,
			BaseURL:   strings.TrimSpace(os.Getenv("CTXFORGE_EMBED_BASE_URL")),
			APIKey:    embedAPIKey(rag.ProviderCloudflare),
			AccountID: embedAccountID(rag.ProviderCloudflare),
		}.Normalize(), true
	}
	for _, f := range emb.Fallback {
		if strings.ToLower(strings.TrimSpace(f)) == rag.ProviderCloudflare {
			return rag.EmbedConfig{
				Provider:  rag.ProviderCloudflare,
				APIKey:    embedAPIKey(rag.ProviderCloudflare),
				AccountID: embedAccountID(rag.ProviderCloudflare),
			}.Normalize(), true
		}
	}
	return rag.EmbedConfig{}, false
}

// addUsageModel merges one model's counts into a usage stat.
func addUsageModel(stat *rag.UsageStat, model string, requests int64, neurons float64) {
	if strings.TrimSpace(model) == "" {
		return
	}
	for i := range stat.Models {
		if stat.Models[i].Model == model {
			stat.Models[i].Requests += requests
			stat.Models[i].Neurons += neurons
			return
		}
	}
	stat.Models = append(stat.Models, rag.UsageModel{Model: model, Requests: requests, Neurons: neurons})
}

// printUsageReport writes the human-readable `rag usage` table.
func printUsageReport(out io.Writer, rep usageReport) {
	fmt.Fprintf(out, "Embedding usage (UTC) %s..%s\n", rep.From, rep.To)
	printed := 0
	for _, d := range rep.Days {
		if len(d.Providers) == 0 {
			continue
		}
		fmt.Fprintf(out, "\n%s\n", d.Day)
		for _, p := range d.Providers {
			fmt.Fprintf(out, "  %-11s %-20s %6d requests", p.Provider, p.Source, p.Requests)
			if p.Neurons > 0 {
				pct := p.Neurons / float64(rag.CloudflareDefaultDailyNeurons) * 100
				fmt.Fprintf(out, "  %.0f neurons (%.1f%% of %d/day)", p.Neurons, pct, rag.CloudflareDefaultDailyNeurons)
			}
			fmt.Fprintln(out)
			for _, m := range p.Models {
				fmt.Fprintf(out, "      %s: %d\n", m.Model, m.Requests)
			}
			printed++
		}
	}
	if printed == 0 {
		fmt.Fprintln(out, "\nNo embedding usage recorded for this range.")
	}
}

// detectDocType guesses a document type from a file extension.
func detectDocType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pdf":
		return "pdf"
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
		return "image"
	case ".go":
		// The pipeline indexes a Go file by symbol (function, method, type,
		// interface, constant, variable) instead of plain text chunks.
		return "go"
	default:
		return "text"
	}
}

// splitCSV splits a comma-separated list, trimming and dropping blanks.
func splitCSV(csv string) []string {
	var out []string
	for _, p := range strings.Split(csv, ",") {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func parseScope(s string) rag.Scope {
	if s == "" {
		return rag.Scope{}
	}
	parts := strings.Split(s, ":")
	if len(parts) == 1 {
		return rag.Scope{ID: parts[0]}
	}
	return rag.Scope{ID: parts[0], Roles: strings.Split(parts[1], ",")}
}

// firstNonEmpty returns the first argument that is not blank.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// flagSet reports whether name was set explicitly on the command line, so a
// project's ctxforge.config.json only supplies defaults the user did not choose.
func flagSet(flags *flag.FlagSet, name string) bool {
	found := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	return found
}

// serve runs the server: the embedded, prebuilt web UI, the human JSON API and
// the machine Context API all from one process. This is the distribution entry
// point; development (build, live-reload UI) lives in the Makefile.
func serve(args []string, in io.Reader, out, errOut io.Writer) int {
	// Flag defaults come from the optional ctxforge.config.json; the served
	// project directory (resolved below) can override host and port, so `serve`
	// and the Vite dev tooling agree on one port without repeating it here.
	cfg, err := config.Load(".")
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(errOut)
	host := flags.String("host", cfg.Host, "bind address; a non-loopback host requires a PIN and an API key")
	port := flags.Int("port", cfg.Port, "bind port")
	key := flags.String("key", "", "machine API bearer key, required for non-loopback hosts (default $CTXFORGE_API_KEY)")
	llmURL := flags.String("ollama", os.Getenv("OLLAMA_URL"), "Local LLM URL (an Ollama-compatible HTTP API; default $OLLAMA_URL or http://localhost:11434)")
	stPath := flags.String("store", "", "SQLite store file (default .ai-context/ctxforge.db)")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge serve [--host HOST] [--port N] [--key KEY] [--ollama URL] [--store FILE] [DIRECTORY]")
		fmt.Fprintln(errOut, "The non-loopback UI PIN is read from CTXFORGE_PIN (ctxforge.env) or prompted for at startup; it is never a flag.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 {
		flags.Usage()
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	// The served project owns its own ctxforge.config.json: when a DIRECTORY is
	// given, its host and port become the defaults (unless a flag set them
	// explicitly) and its ctxforge.env is loaded too, so the config travels with
	// the project rather than the working directory.
	qCfg := cfg.Qdrant
	rCfg := cfg.Retrieval
	eCfg := cfg.Embedding
	if root != "." {
		projCfg, perr := config.Load(root)
		if perr != nil {
			fmt.Fprintln(errOut, perr)
			return 2
		}
		if !flagSet(flags, "host") {
			*host = projCfg.Host
		}
		if !flagSet(flags, "port") {
			*port = projCfg.Port
		}
		qCfg = projCfg.Qdrant
		rCfg = projCfg.Retrieval
		eCfg = projCfg.Embedding
		config.LoadEnvFile(root)
	}
	// The API key may come from the project's ctxforge.env, loaded just above, so
	// read it after that rather than as a flag default (which ran too early).
	if !flagSet(flags, "key") {
		*key = os.Getenv("CTXFORGE_API_KEY")
	}
	if *port < 1 || *port > 65535 {
		flags.Usage()
		return 2
	}
	storePath := *stPath
	if storePath == "" {
		storePath = defaultStorePath(root)
	}
	loopback := server.IsLoopback(*host)
	pin := ""
	if !loopback {
		// The PIN is never a flag: it would leak through the process list (ps)
		// and shell history. Read it from CTXFORGE_PIN (ctxforge.env) first, and
		// otherwise prompt for it with the echo off.
		pin = strings.TrimSpace(os.Getenv("CTXFORGE_PIN"))
		if pin == "" && isInteractive(in) {
			pin, err = promptSecret(in, out, "Access PIN for the UI (input hidden): ")
			if err != nil {
				fmt.Fprintln(errOut, err)
				return 2
			}
			pin = strings.TrimSpace(pin)
		}
		if pin == "" {
			fmt.Fprintln(errOut, "Refusing to bind to a non-loopback address without a UI PIN.")
			fmt.Fprintln(errOut, "Set CTXFORGE_PIN in ctxforge.env (written by `ctxforge init`) or run interactively to be prompted.")
			return 2
		}
		if strings.TrimSpace(*key) == "" {
			fmt.Fprintln(errOut, "Refusing to bind to a non-loopback address without an API key.")
			fmt.Fprintln(errOut, "Pass --key <secret> or set CTXFORGE_API_KEY in ctxforge.env; clients send it as 'Authorization: Bearer <secret>'.")
			return 2
		}
	}
	addr := net.JoinHostPort(*host, strconv.Itoa(*port))
	embedChainList, err := embedChain(eCfg)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	if notice := embedKeyNotice(embedChainList); notice != "" {
		fmt.Fprintln(errOut, notice)
	}
	srv, err := server.New(server.Config{
		Root:            root,
		Addr:            addr,
		PIN:             pin,
		APIKey:          strings.TrimSpace(*key),
		LLMURL:          *llmURL,
		StorePath:       storePath,
		Version:         version,
		QdrantEnabled:   qCfg.Enabled,
		QdrantHost:      qCfg.Host,
		QdrantPort:      qCfg.Port,
		QdrantTLS:       qCfg.TLS,
		QdrantAPIKey:    qdrantAPIKey(),
		Retrieval:       rCfg.Pipeline(),
		EmbedChain:      embedChainList,
		EmbedStrategy:   resolveEmbedStrategy(eCfg),
		EmbedDailyLimit: eCfg.DailyLimit,
	})
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer srv.Close()

	displayHost := *host
	if *host == "0.0.0.0" || *host == "::" {
		displayHost = "localhost"
	}
	base := fmt.Sprintf("http://%s", net.JoinHostPort(displayHost, strconv.Itoa(*port)))
	exposed := ""
	if !loopback {
		exposed = " (reachable from other machines on this network)"
	}
	fmt.Fprintf(out, "Context Forge UI: %s%s\n", base, exposed)
	fmt.Fprintf(out, "Context API: %s/v1\n", base)
	fmt.Fprintf(out, "MCP (HTTP): %s/mcp\n", base)
	fmt.Fprintf(out, "Project root: %s\n", root)
	fmt.Fprintf(out, "Knowledge store: %s\n", storePath)
	if !loopback {
		fmt.Fprintln(out, "Exposed to this network: the browser asks for the UI PIN to unlock; /v1 and /mcp require the API key.")
	} else {
		fmt.Fprintln(out, "Open to this machine only (loopback). No PIN or API key required.")
	}
	fmt.Fprintln(out, "Press Ctrl+C to stop.")
	// Use an explicit http.Server with header/read/write/idle timeouts instead
	// of http.ListenAndServe: a stalled client can no longer hold a connection
	// open indefinitely. The budgets are generous because analysis requests can
	// be long, but they still bound Slowloris-style abuse.
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	if err := httpSrv.ListenAndServe(); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

// mcp serves the knowledge store to an MCP client over stdio.
func mcp(args []string, in io.Reader, out, errOut io.Writer) int {
	// The advertised Context API base defaults to the ctxforge.config.json
	// address so the stdio server points clients at the same `ctxforge serve`
	// instance.
	cfg, err := config.Load(".")
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	flags := flag.NewFlagSet("mcp", flag.ContinueOnError)
	flags.SetOutput(errOut)
	stPath := flags.String("store", "", "SQLite store file (default .ai-context/ctxforge.db)")
	apiBase := flags.String("api", cfg.BaseURL(), "Context API base URL advertised to clients")
	llmURL := flags.String("ollama", os.Getenv("OLLAMA_URL"), "Local LLM URL (an Ollama-compatible HTTP API; default $OLLAMA_URL or http://localhost:11434)")
	model := flags.String("model", "", "embedding model (default: the configured model)")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge mcp [--store FILE] [--api URL] [--ollama URL] [--model NAME] [DIRECTORY]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 {
		flags.Usage()
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	// The project owns its own ctxforge.config.json; when a DIRECTORY is given
	// its advertised Context API base becomes the default (unless --api was set
	// explicitly) and its ctxforge.env is loaded too.
	eCfg := cfg.Embedding
	if root != "." {
		projCfg, perr := config.Load(root)
		if perr != nil {
			fmt.Fprintln(errOut, perr)
			return 2
		}
		if !flagSet(flags, "api") {
			*apiBase = projCfg.BaseURL()
		}
		eCfg = projCfg.Embedding
		config.LoadEnvFile(root)
	}
	storePath := *stPath
	if storePath == "" {
		storePath = defaultStorePath(root)
	}
	embedChainList, err := embedChain(eCfg)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	if notice := embedKeyNotice(embedChainList); notice != "" {
		fmt.Fprintln(errOut, notice)
	}
	srv, err := mcpserver.New(mcpserver.Config{
		StorePath:       storePath,
		LLMURL:          *llmURL,
		EmbeddingModel:  *model,
		APIBase:         *apiBase,
		Root:            root,
		EmbedChain:      embedChainList,
		EmbedStrategy:   resolveEmbedStrategy(eCfg),
		EmbedDailyLimit: eCfg.DailyLimit,
	})
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer srv.Close()
	if err := srv.Serve(in, out); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}
