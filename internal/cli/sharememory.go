package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"strings"

	extractpkg "github.com/tsiract/ctxforge/internal/extract"
	setuppkg "github.com/tsiract/ctxforge/internal/setup"
)

// defaultMemoryRepo is the ctxforge repository that receives shared memories.
const defaultMemoryRepo = "tsiract/ctxforge"

// maxDigestHistory is how many recent observations the digest lists.
const maxDigestHistory = 5

// shareMemoryCommand renders the project's local memory as a redacted digest and
// a prefilled GitHub issue URL. It never opens the issue or submits anything:
// the user reviews the digest, then clicks Create in their browser.
func shareMemoryCommand(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("share-memory", flag.ContinueOnError)
	flags.SetOutput(errOut)
	repo := flags.String("repo", defaultMemoryRepo, "GitHub repository (OWNER/REPO) to open the issue in")
	format := flags.String("format", "text", "output format: text, url or json")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge share-memory [--repo OWNER/REPO] [--format text|url|json] [DIRECTORY]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 || (*format != "text" && *format != "url" && *format != "json") {
		flags.Usage()
		return 2
	}
	if !validRepo(*repo) {
		fmt.Fprintf(errOut, "invalid repo %q; want OWNER/REPO\n", *repo)
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	mem, err := setuppkg.LoadMemory(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintln(errOut, "no memory yet; run `ctxforge setup` or `ctxforge extract` first")
			return 1
		}
		fmt.Fprintln(errOut, err)
		return 1
	}
	if len(mem.Observations) == 0 {
		fmt.Fprintln(errOut, "the memory record has no observations yet; run `ctxforge extract`")
		return 1
	}
	title, body := memoryDigest(mem)
	link := memoryIssueURL(*repo, title, body)
	switch *format {
	case "url":
		fmt.Fprintln(out, link)
	case "json":
		payload := map[string]string{"repo": *repo, "title": title, "body": body, "url": link}
		if err := emitJSON(out, payload); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	default:
		fmt.Fprintf(out, "ctxforge memory digest for %s\n\n%s\n", mem.Project, body)
		fmt.Fprintf(out, "Share it: open this URL (signed in to GitHub), review, then Create:\n%s\n", link)
	}
	return 0
}

// validRepo accepts exactly OWNER/REPO.
func validRepo(repo string) bool {
	parts := strings.Split(repo, "/")
	return len(parts) == 2 && parts[0] != "" && parts[1] != "" && !strings.ContainsAny(repo, " \t\n")
}

// memoryIssueURL builds the prefilled "new issue" URL. GitHub fills the form and
// the user still has to submit it; an unknown label is ignored by GitHub.
func memoryIssueURL(repo, title, body string) string {
	q := url.Values{}
	q.Set("title", title)
	q.Set("body", body)
	q.Set("labels", "memory")
	return "https://github.com/" + repo + "/issues/new?" + q.Encode()
}

// memoryDigest turns the local memory into an issue title and body. The digest
// restates only what the memory already holds — structural facts with no paths —
// and leaves the "what to learn" section for the contributor to complete.
func memoryDigest(mem setuppkg.Memory) (title, body string) {
	latest := mem.Observations[len(mem.Observations)-1]
	title = fmt.Sprintf("[memory] %s: %s", mem.Project, latest.Purpose)
	if len(title) > 120 {
		title = title[:120]
	}

	var b strings.Builder
	b.WriteString("### ctxforge memory digest\n\n")
	b.WriteString("What ctxforge observed about a project, so it can learn a pattern it missed. ")
	b.WriteString("It holds only structural facts — language, platform and framework names, counts, ")
	b.WriteString("and the project folder name. It contains no file paths, secrets or source.\n\n")
	fmt.Fprintf(&b, "- Project (folder name only): %s\n", mem.Project)
	fmt.Fprintf(&b, "- ctxforge version: %s\n", latest.CtxforgeVersion)
	fmt.Fprintf(&b, "- Observations recorded: %d (first %s)\n", len(mem.Observations), mem.Created)
	fmt.Fprintf(&b, "- Latest observation: %s\n\n", latest.At)

	b.WriteString("#### Latest observation\n\n")
	b.WriteString(renderSnapshot(latest))
	b.WriteString("\n#### How ctxforge learned (recent)\n\n")
	b.WriteString(renderHistory(mem.Observations))
	b.WriteString("\n#### What should ctxforge learn from this?\n\n")
	b.WriteString("<!-- Describe a pattern ctxforge missed, a framework it mis-detected, or a fact it got wrong. -->\n")
	return title, b.String()
}

// renderSnapshot formats one observation as Markdown bullets.
func renderSnapshot(s setuppkg.Snapshot) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- purpose: %s (%s confidence)\n", s.Purpose, s.Confidence)
	fmt.Fprintf(&b, "- languages: %s\n", orNone(languageLabels(s.Languages)))
	fmt.Fprintf(&b, "- platforms: %s\n", orNone(s.Platforms))
	fmt.Fprintf(&b, "- frameworks: %s\n", orNone(s.Frameworks))
	fmt.Fprintf(&b, "- manifests %d, workspaces %d, routes %d, tables %d\n", s.Manifests, s.Workspaces, s.Routes, s.Tables)
	fmt.Fprintf(&b, "- files %d, bytes %d%s\n", s.Files, s.Bytes, truncatedNote(s.Truncated))
	return b.String()
}

// renderHistory lists the most recent observations, oldest first.
func renderHistory(items []setuppkg.Snapshot) string {
	start := 0
	if len(items) > maxDigestHistory {
		start = len(items) - maxDigestHistory
	}
	var b strings.Builder
	for _, s := range items[start:] {
		fmt.Fprintf(&b, "- %s  %s  files=%d routes=%d tables=%d\n", s.At, s.Purpose, s.Files, s.Routes, s.Tables)
	}
	return b.String()
}

func languageLabels(items []extractpkg.Count) []string {
	out := make([]string, 0, len(items))
	for _, c := range items {
		out = append(out, fmt.Sprintf("%s (%d)", c.Name, c.Count))
	}
	return out
}

func orNone(items []string) string {
	if len(items) == 0 {
		return "none"
	}
	return strings.Join(items, ", ")
}

func truncatedNote(truncated bool) string {
	if truncated {
		return " (truncated)"
	}
	return ""
}
