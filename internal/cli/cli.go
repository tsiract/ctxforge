// Package cli provides the command-line interface.
package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"crypto/rand"
	"encoding/hex"

	"github.com/tsiract/ctxforge/internal/agent"
	"github.com/tsiract/ctxforge/internal/detection"
	extractpkg "github.com/tsiract/ctxforge/internal/extract"
	packpkg "github.com/tsiract/ctxforge/internal/pack"
	"github.com/tsiract/ctxforge/internal/registry"
	"github.com/tsiract/ctxforge/internal/similar"
	"github.com/tsiract/ctxforge/internal/skillbundle"
	"github.com/tsiract/ctxforge/skills"
	"sort"

	"github.com/tsiract/ctxforge/internal/freshness"
	"github.com/tsiract/ctxforge/internal/gostructure"
	"github.com/tsiract/ctxforge/internal/repository"
)

const version = "0.1.0-dev"
const help = `Context Forge: project skills and agent-guided investigation

Usage:
  ctxforge version
  ctxforge agents list|inspect|detect|install|validate ...
  ctxforge skill list|inspect|export ...
  ctxforge init [--agent NAME] [DIRECTORY]
  ctxforge analyze [--agent NAME] [--model MODEL] [--effort LEVEL] [--yes] [DIRECTORY]
  ctxforge extract [--output FILE] [--max-files N] [--tag NAME] [DIRECTORY]
  ctxforge search --query TEXT [--limit N] [--cache FILE] [DIRECTORY]
  ctxforge pack [--output FILE] [--budget N] [--query TEXT] [DIRECTORY]
  ctxforge inventory [--output FILE] [DIRECTORY]
  ctxforge symbols [DIRECTORY]
  ctxforge validate --inventory FILE [DIRECTORY]

Init installs the bundled skill in the current project. Analyze launches an agent.
Extract reports language-neutral project facts as JSON for the skill to cite.
Search ranks files by lexical similarity and caches the index locally.
Pack writes one bounded context document; it runs no project code.
Inventory emits JSON or creates FILE without overwriting it.
Agent launch may transmit project data; confirmation is required.
`

func Run(args []string, out, errOut io.Writer) int {
	return RunWithInput(args, strings.NewReader(""), out, errOut)
}

func RunWithInput(args []string, in io.Reader, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(out, help)
		return 0
	}
	switch args[0] {
	case "help", "--help", "-h":
		fmt.Fprint(out, help)
		return 0
	case "version":
		if len(args) != 1 {
			fmt.Fprintln(errOut, "version accepts no arguments")
			return 2
		}
		fmt.Fprintln(out, version)
		return 0
	case "skill":
		return skillCommand(args[1:], out, errOut)
	case "agents":
		return agents(args[1:], out, errOut)
	case "init":
		return initSkill(args[1:], in, out, errOut)
	case "analyze":
		return launch(args[1:], in, out, errOut)
	case "extract":
		return extract(args[1:], out, errOut)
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
	f, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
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
	output := flags.String("output", "", "create JSON facts at this path (must not already exist)")
	maxFiles := flags.Int("max-files", 20000, "stop after this many files; 0 scans all (large trees cost time)")
	present := true
	tagList := flags.String("tag", "", "comma-separated language or platform tags to match; empty disables checking")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge extract [--output FILE] [--max-files N] [--tag NAME,...] [DIRECTORY]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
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
	data, err := json.MarshalIndent(facts, "", "  ")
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
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge search --query TEXT [--limit N] [--max-files N] [--cache FILE] [--no-cache] [DIRECTORY]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if strings.TrimSpace(*query) == "" || *limit <= 0 || *maxFiles < 0 || flags.NArg() > 1 {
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
	hits := ix.Query(*query, *limit)
	if err = emitJSON(out, struct {
		Query      string        `json:"query"`
		Hits       []similar.Hit `json:"hits"`
		Stats      similar.Stats `json:"stats"`
		Method     string        `json:"method"`
		Limitation string        `json:"limitation"`
	}{*query, hits, ix.Stats, ix.Method, "Lexical similarity only: shared words and identifiers rank a file higher. It does not understand meaning and does not prove relevance."}); err != nil {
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
func selectAgent(in io.Reader, out io.Writer, choices []agent.Adapter) (agent.Adapter, error) {
	if len(choices) == 0 {
		return agent.Adapter{}, fmt.Errorf("no supported agent CLI found on PATH")
	}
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
func initSkill(args []string, in io.Reader, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(errOut)
	name := flags.String("agent", "", "claude, codex, copilot, cursor, trae, or kiro")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 {
		fmt.Fprintln(errOut, "init accepts at most one directory")
		return 2
	}
	var a agent.Adapter
	var ok bool
	var err error
	if *name == "" {
		a, err = selectAgent(in, out, agent.All())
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
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	created, err := agent.Install(root, a)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if created {
		fmt.Fprintf(out, "Installed %s\n", agent.SkillPath(root, a))
	} else {
		fmt.Fprintf(out, "Already installed: %s\n", agent.SkillPath(root, a))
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
		fmt.Fprintln(errOut, "Selected target has no supported CLI launch here; open its IDE chat and ask it to use ctxforge-analyze")
		return 1
	}
	exe, err := exec.LookPath(a.Executable)
	if err != nil {
		fmt.Fprintf(errOut, "agent CLI %s not found on PATH\n", a.Executable)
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
