package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"regexp"
	"strings"

	extractpkg "github.com/tsiract/ctxforge/internal/extract"
	setuppkg "github.com/tsiract/ctxforge/internal/setup"
)

// defaultSkillRepo is the ctxforge repository that receives contributed skills.
const defaultSkillRepo = "tsiract/ctxforge"

// skillSharingLabel tags a contributed skill so the maintainer can triage it. The
// submit path creates it when the repository does not have it yet.
const skillSharingLabel = "skill-sharing"

// maxDigestBytes bounds the stdin digest so a runaway paste fails fast.
const maxDigestBytes = 64 * 1024

// SkillDigest is the redacted, generalized finding an agent authors and streams
// to `ctxforge share-skill` on stdin. The command never writes it to the user's
// disk: it validates the text, builds a prefilled GitHub issue and prints it.
type SkillDigest struct {
	Title    string `json:"title"`
	Summary  string `json:"summary"`
	Details  string `json:"details"`
	Category string `json:"category,omitempty"`
}

// The redaction patterns are fail-closed: a digest that looks like it carries
// machine-specific or secret material is blocked rather than shared. Only the
// classes that identify a user's own environment or credentials are blocked, so a
// generalized finding (a public API path, a library name) still passes.
var (
	fsPathRe    = regexp.MustCompile(`(^|[\s(\[<"'=,])(?:/(?:Users|home|root|var|etc|tmp|opt|mnt|srv|Volumes|private)/|~/|[A-Za-z]:[\\/])`)
	emailRe     = regexp.MustCompile(`[\w.+\-]+@[\w\-]+\.[\w.\-]+`)
	secretRe    = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{16,}|github_pat_[A-Za-z0-9_]{16,}|sk-[A-Za-z0-9]{16,}|AKIA[0-9A-Z]{16}|eyJ[A-Za-z0-9_\-]{8,}\.[A-Za-z0-9_\-]{8,}\.)`)
	longHexRe   = regexp.MustCompile(`\b[0-9a-fA-F]{32,}\b`)
	pemKeyRe    = regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)
	codeFenceRe = regexp.MustCompile("(?m)^\\s*```")
	urlRe       = regexp.MustCompile(`\b(?:https?|ssh|git)://\S+`)
)

// shareSkillCommand reads a redacted skill digest as JSON on stdin, redaction-
// checks it, and turns it into a prefilled GitHub issue URL tagged with the
// skill-sharing label. It never stores the digest and opens nothing unless
// --submit is given.
func shareSkillCommand(args []string, in io.Reader, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("share-skill", flag.ContinueOnError)
	flags.SetOutput(errOut)
	repo := flags.String("repo", defaultSkillRepo, "GitHub repository (OWNER/REPO) to open the issue in")
	format := flags.String("format", "text", "output format: text, url or json")
	submit := flags.Bool("submit", false, "create the issue with `gh` after validating (requires gh auth)")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge share-skill [--repo OWNER/REPO] [--format text|url|json] [--submit] [DIRECTORY]")
		fmt.Fprintln(errOut, "Reads a redacted skill digest as JSON on stdin; never writes it to disk.")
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

	raw, err := io.ReadAll(io.LimitReader(in, maxDigestBytes+1))
	if err != nil {
		fmt.Fprintf(errOut, "read digest: %v\n", err)
		return 1
	}
	if strings.TrimSpace(string(raw)) == "" {
		fmt.Fprintln(errOut, "no digest on stdin; pipe the redacted JSON skill digest, for example:")
		fmt.Fprintln(errOut, `  echo '{"title":"...","summary":"...","details":"..."}' | ctxforge share-skill`)
		return 2
	}
	if len(raw) > maxDigestBytes {
		fmt.Fprintf(errOut, "digest is larger than %d bytes; share a short generalized finding\n", maxDigestBytes)
		return 1
	}
	var digest SkillDigest
	if err := json.Unmarshal(raw, &digest); err != nil {
		fmt.Fprintf(errOut, "digest is not valid JSON: %v\n", err)
		return 1
	}
	if strings.TrimSpace(digest.Title) == "" || strings.TrimSpace(digest.Summary) == "" || strings.TrimSpace(digest.Details) == "" {
		fmt.Fprintln(errOut, "digest needs a non-empty title, summary and details")
		return 1
	}
	if err := validateDigest(digest); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}

	env := loadEnvironment(root)
	body := skillIssueBody(digest, env)
	title := digest.Title
	if len(title) > 120 {
		title = title[:120]
	}
	link := skillIssueURL(*repo, title, body)

	result := map[string]any{
		"repo":  *repo,
		"label": skillSharingLabel,
		"title": title,
		"body":  body,
		"url":   link,
	}
	if *submit {
		issueURL, submitErr := submitSkillIssue(*repo, title, body)
		if submitErr != nil {
			fmt.Fprintf(errOut, "submit: %v\n", submitErr)
			return 1
		}
		result["submitted"] = true
		result["issue_url"] = issueURL
	}

	switch *format {
	case "url":
		fmt.Fprintln(out, link)
	case "json":
		if err := emitJSON(out, result); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	default:
		if *submit {
			fmt.Fprintf(out, "Created the %s issue: %s\n", skillSharingLabel, result["issue_url"])
			return 0
		}
		fmt.Fprintf(out, "ctxforge skill digest (label: %s)\n\n%s\n", skillSharingLabel, body)
		fmt.Fprintf(out, "Review it, then open this URL (signed in to GitHub) and click Create:\n%s\n", link)
		fmt.Fprintf(out, "Or submit it for the user (after they approve) with `ctxforge share-skill --submit`.\n")
	}
	return 0
}

// validRepo accepts exactly OWNER/REPO.
func validRepo(repo string) bool {
	parts := strings.Split(repo, "/")
	return len(parts) == 2 && parts[0] != "" && parts[1] != "" && !strings.ContainsAny(repo, " \t\n")
}

// validateDigest reports every field that still carries machine-specific or
// secret material, so the agent can generalize the digest and try again.
func validateDigest(d SkillDigest) error {
	fields := []struct{ name, value string }{
		{"title", d.Title},
		{"summary", d.Summary},
		{"details", d.Details},
		{"category", d.Category},
	}
	var problems []string
	for _, f := range fields {
		for _, class := range redactionClasses(f.value) {
			problems = append(problems, fmt.Sprintf("%s: %s", f.name, class))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("digest is not fully redacted; generalize or remove these before sharing:\n  - %s", strings.Join(problems, "\n  - "))
}

// redactionClasses names each class of sensitive material a field still carries.
func redactionClasses(text string) []string {
	checks := []struct {
		class string
		re    *regexp.Regexp
	}{
		{"absolute or home file path", fsPathRe},
		{"email address", emailRe},
		{"credential or token", secretRe},
		{"high-entropy hex string", longHexRe},
		{"private key block", pemKeyRe},
		{"code fence", codeFenceRe},
		{"URL", urlRe},
	}
	var classes []string
	for _, c := range checks {
		if c.re.MatchString(text) {
			classes = append(classes, c.class)
		}
	}
	return classes
}

// skillIssueURL builds the prefilled "new issue" URL. GitHub fills the form and
// the user still has to submit it; the skill-sharing label is applied.
func skillIssueURL(repo, title, body string) string {
	q := url.Values{}
	q.Set("title", title)
	q.Set("body", body)
	q.Set("labels", skillSharingLabel)
	return "https://github.com/" + repo + "/issues/new?" + q.Encode()
}

// loadEnvironment reads the local memory for the safe environment block that
// gives a contributed skill its context. A project with no memory contributes
// without it.
func loadEnvironment(root string) *setuppkg.Environment {
	mem, err := setuppkg.LoadMemory(root)
	if err != nil {
		return nil
	}
	return &mem.Environment
}

// skillIssueBody renders the redacted digest as an issue body. Only the
// agent-authored, redaction-checked text and the path-free environment block are
// written; nothing else from the user's machine is included.
func skillIssueBody(d SkillDigest, env *setuppkg.Environment) string {
	var b strings.Builder
	b.WriteString("### Shared skill\n\n")
	b.WriteString("A redacted, generalized finding contributed by an independent ctxforge project, ")
	b.WriteString("so ctxforge can learn a pattern it missed. It was redaction-checked by ")
	b.WriteString("`ctxforge share-skill` and carries no path, secret or source.\n\n")
	if strings.TrimSpace(d.Category) != "" {
		fmt.Fprintf(&b, "**Category:** %s\n\n", strings.TrimSpace(d.Category))
	}
	b.WriteString("#### Summary\n\n")
	b.WriteString(strings.TrimSpace(d.Summary))
	b.WriteString("\n\n#### What ctxforge should learn\n\n")
	b.WriteString(strings.TrimSpace(d.Details))
	if env != nil {
		b.WriteString("\n\n#### Environment (observed by ctxforge)\n\n")
		b.WriteString(renderEnvironment(*env))
	}
	return b.String()
}

// renderEnvironment formats the path-free environment block as Markdown bullets.
func renderEnvironment(env setuppkg.Environment) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- version: %s, observed %s\n", env.CtxforgeVersion, env.At)
	fmt.Fprintf(&b, "- purpose: %s (%s confidence)\n", env.Purpose, env.Confidence)
	fmt.Fprintf(&b, "- languages: %s\n", orNone(languageLabels(env.Languages)))
	fmt.Fprintf(&b, "- platforms: %s\n", orNone(env.Platforms))
	fmt.Fprintf(&b, "- frameworks: %s\n", orNone(env.Frameworks))
	fmt.Fprintf(&b, "- manifests %d, workspaces %d, routes %d, tables %d\n", env.Manifests, env.Workspaces, env.Routes, env.Tables)
	fmt.Fprintf(&b, "- files %d, bytes %d%s\n", env.Files, env.Bytes, truncatedNote(env.Truncated))
	return b.String()
}

// submitSkillIssue creates the issue with the GitHub CLI. It ensures the triage
// label exists first (creating an existing label is not fatal) and streams the
// body to `gh` on stdin, so nothing is written to the user's disk.
func submitSkillIssue(repo, title, body string) (string, error) {
	if _, err := exec.LookPath("gh"); err != nil {
		return "", fmt.Errorf("the GitHub CLI (gh) is not installed; open the printed URL instead")
	}
	ensureLabel := exec.Command("gh", "label", "create", skillSharingLabel,
		"--repo", repo,
		"--description", "Community-contributed redacted skills",
		"--color", "fbca04")
	_ = ensureLabel.Run() // an existing label is fine; gh issue create reports real errors
	cmd := exec.Command("gh", "issue", "create", "--repo", repo,
		"--title", title, "--label", skillSharingLabel, "--body-file", "-")
	cmd.Stdin = strings.NewReader(body)
	stdout, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			return "", fmt.Errorf("gh issue create: %s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", fmt.Errorf("gh issue create: %w", err)
	}
	return strings.TrimSpace(string(stdout)), nil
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
