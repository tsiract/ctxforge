// Package questions persists investigation clarifications as Markdown files
// under .ai-context/questions/.
//
// The analysis (the ctxforge-analyze skill) creates questions and the user
// answers them. Nothing here invents a question or an answer: this package only
// stores what the investigation raised and what the user replied, so the agent
// can read the answers on its next session and the CLI and the tooling UI share
// one source of truth. The field set follows
// references/06-clarification-and-deviations.md.
package questions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DirName is the folder, under .ai-context, that holds the question files.
const DirName = "questions"

// validStatus is the closed status set from the skill contract.
var validStatus = map[string]bool{
	"open": true, "answered": true, "deferred": true,
	"unknown": true, "superseded": true, "resolved": true,
}

// Question is one clarification: a gap the analysis found and the user's answer.
type Question struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	Priority   string `json:"priority"`
	Question   string `json:"question"`
	Why        string `json:"why"`
	Answer     string `json:"answer"`
	Respondent string `json:"respondent"`
	Date       string `json:"date"`
	Affects    string `json:"affects"`
	References string `json:"references"`
	File       string `json:"file,omitempty"`
}

// Dir returns the questions directory for a project root.
func Dir(root string) string { return filepath.Join(root, ".ai-context", DirName) }

// List returns every stored question, sorted by id. A missing directory is not
// an error: it simply means the analysis has raised nothing yet.
func List(root string) ([]Question, error) {
	entries, err := os.ReadDir(Dir(root))
	if err != nil {
		if os.IsNotExist(err) {
			return []Question{}, nil
		}
		return nil, err
	}
	out := []Question{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(Dir(root), e.Name()))
		if err != nil {
			return nil, err
		}
		q := parse(data)
		if q.ID == "" {
			q.ID = strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		}
		q.File = e.Name()
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Get returns one question by id.
func Get(root, id string) (Question, error) {
	id = sanitizeID(id)
	if id == "" {
		return Question{}, errors.New("invalid question id")
	}
	data, err := os.ReadFile(filepath.Join(Dir(root), id+".md"))
	if err != nil {
		return Question{}, err
	}
	q := parse(data)
	if q.ID == "" {
		q.ID = id
	}
	q.File = id + ".md"
	return q, nil
}

// Add records a new question raised by the analysis. It never replaces an
// existing file.
func Add(root string, q Question) (Question, error) {
	q.ID = sanitizeID(q.ID)
	if q.ID == "" {
		return Question{}, errors.New("a question id (letters, digits, -_. ) is required")
	}
	if strings.TrimSpace(q.Question) == "" {
		return Question{}, errors.New("question text is required")
	}
	if q.Status == "" {
		q.Status = "open"
	}
	if !validStatus[q.Status] {
		return Question{}, fmt.Errorf("invalid status %q", q.Status)
	}
	if strings.TrimSpace(q.Priority) == "" {
		q.Priority = "optional"
	}
	dir := Dir(root)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Question{}, err
	}
	path := filepath.Join(dir, q.ID+".md")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return Question{}, err
	}
	_, writeErr := f.Write(serialize(q))
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return Question{}, err
	}
	q.File = q.ID + ".md"
	return q, nil
}

// Answer records the user's reply to an existing question. It is the only write
// a user performs here; questions themselves are created by the analysis.
func Answer(root, id, answer, respondent, status string) (Question, error) {
	if strings.TrimSpace(answer) == "" {
		return Question{}, errors.New("answer text is required")
	}
	q, err := Get(root, id)
	if err != nil {
		return Question{}, err
	}
	if status == "" {
		status = "answered"
	}
	if !validStatus[status] {
		return Question{}, fmt.Errorf("invalid status %q", status)
	}
	q.Answer = answer
	q.Respondent = strings.TrimSpace(respondent)
	q.Date = time.Now().UTC().Format("2006-01-02")
	q.Status = status
	return q, write(root, q)
}

func write(root string, q Question) error {
	if err := os.MkdirAll(Dir(root), 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(Dir(root), q.ID+".md"), serialize(q), 0o600)
}

// parse reads the documented file shape: a small frontmatter block followed by
// the `## Question`, `## Why it matters` and `## Answer` sections. Unknown keys
// and missing sections degrade to empty fields rather than an error, so a file
// the agent wrote by hand still loads.
func parse(data []byte) Question {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	q := Question{}
	rest := text
	if strings.HasPrefix(text, "---\n") {
		if end := strings.Index(text[4:], "\n---"); end >= 0 {
			for _, line := range strings.Split(text[4:4+end], "\n") {
				key, value, ok := strings.Cut(line, ":")
				if !ok {
					continue
				}
				setField(&q, strings.TrimSpace(key), strings.TrimSpace(value))
			}
			rest = strings.TrimPrefix(text[4+end+4:], "\n")
		}
	}
	sec := sections(rest)
	q.Question = sec["Question"]
	q.Why = sec["Why it matters"]
	q.Answer = sec["Answer"]
	return q
}

// sections splits a Markdown body into its `## Heading` blocks.
func sections(text string) map[string]string {
	out := map[string]string{}
	current := ""
	var b strings.Builder
	flush := func() {
		if current != "" {
			out[current] = strings.TrimSpace(b.String())
		}
		b.Reset()
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "## ") {
			flush()
			current = strings.TrimSpace(line[len("## "):])
			continue
		}
		if current != "" {
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	flush()
	return out
}

func setField(q *Question, key, value string) {
	switch strings.ToLower(key) {
	case "id":
		q.ID = value
	case "status":
		q.Status = value
	case "priority":
		q.Priority = value
	case "respondent":
		q.Respondent = value
	case "date":
		q.Date = value
	case "affects":
		q.Affects = value
	case "references":
		q.References = value
	}
}

func serialize(q Question) []byte {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "id: %s\n", q.ID)
	fmt.Fprintf(&b, "status: %s\n", q.Status)
	fmt.Fprintf(&b, "priority: %s\n", q.Priority)
	fmt.Fprintf(&b, "affects: %s\n", inline(q.Affects))
	fmt.Fprintf(&b, "references: %s\n", inline(q.References))
	fmt.Fprintf(&b, "respondent: %s\n", inline(q.Respondent))
	fmt.Fprintf(&b, "date: %s\n", inline(q.Date))
	b.WriteString("---\n\n")
	b.WriteString("## Question\n")
	b.WriteString(strings.TrimSpace(q.Question))
	b.WriteString("\n\n## Why it matters\n")
	b.WriteString(strings.TrimSpace(q.Why))
	b.WriteString("\n\n## Answer\n")
	b.WriteString(strings.TrimSpace(q.Answer))
	b.WriteString("\n")
	return []byte(b.String())
}

// inline keeps a value on one line so the frontmatter stays parseable.
func inline(v string) string { return strings.Join(strings.Fields(v), " ") }

// sanitizeID accepts a filename-safe id only, so a question id can never escape
// the questions directory.
func sanitizeID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" || id == "." || id == ".." {
		return ""
	}
	for _, r := range id {
		ok := r == '-' || r == '_' || r == '.' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if !ok {
			return ""
		}
	}
	return id
}
