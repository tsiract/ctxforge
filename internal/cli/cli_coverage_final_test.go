package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/tsiract/ctxforge/internal/integrations"
)

// failWriter fails every write so the post-computation error branches (emitJSON
// and raw out.Write) are exercised deterministically without a real failure.
type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

// runFn runs fn as a subtest asserting the returned exit code.
func runFn(t *testing.T, name string, want int, fn func() int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		if got := fn(); got != want {
			t.Fatalf("%s returned %d, want %d", name, got, want)
		}
	})
}

// TestOutputFailureBranches drives the emitJSON / out.Write failure path of every
// command that renders JSON or text to the caller.
func TestOutputFailureBranches(t *testing.T) {
	root := t.TempDir()
	w := failWriter{}
	discard := io.Discard

	// A question so the questions "show" path reaches its emitJSON.
	if code := questionsCommand([]string{"add", "--id", "q1", "--question", "Which queue?", root}, discard, discard); code != 0 {
		t.Fatalf("seed question: %d", code)
	}

	// A valid inventory so validate mounts Compare and reaches emitJSON.
	validInv := filepath.Join(root, "inv.json")
	if err := os.WriteFile(validInv, []byte(`{"schema_version":1,"classification":"observed","files":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// An inventory that Compare rejects, to hit its error branch.
	badInv := filepath.Join(root, "bad.json")
	if err := os.WriteFile(badInv, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if len(integrations.Templates()) == 0 {
		t.Fatal("no integration templates available")
	}
	// "search" is the short name accepted by `integrations inspect/install`
	// (Template.Name carries the workflow's display name, not the short name).
	tmplName := "search"

	zipOut := filepath.Join(root, "skill.zip")
	extractOut := filepath.Join(root, "facts.json")

	cases := []struct {
		name string
		want int
		fn   func() int
	}{
		{"extract", 1, func() int { return extract([]string{root}, w, discard) }},
		{"extract-tag-output", 1, func() int {
			return extract([]string{"--output", extractOut, "--tag", "not-a-language", root}, discard, discard)
		}},
		{"inventory", 1, func() int { return inventory([]string{root}, w, discard) }},
		{"symbols", 1, func() int { return symbols([]string{root}, w, discard) }},
		{"validate-valid-json", 1, func() int { return validate([]string{"--inventory", validInv, root}, w, discard) }},
		{"validate-compare-error", 1, func() int { return validate([]string{"--inventory", badInv, root}, w, discard) }},
		{"pack", 1, func() int { return pack([]string{root}, w, discard) }},
		{"search", 1, func() int {
			return search([]string{"--query", "login", "--no-cache", root}, w, discard)
		}},
		{"history", 1, func() int { return history([]string{root}, w, discard) }},

		{"agents-manage", 1, func() int { return agentsManage("repair", []string{"--agent", "claude", root}, w, discard) }},
		{"agents-list", 1, func() int { return agents([]string{"list"}, w, discard) }},
		{"agents-inspect", 1, func() int { return agents([]string{"inspect", "claude"}, w, discard) }},
		{"agents-detect", 1, func() int { return agents([]string{"detect"}, w, discard) }},
		{"agents-install", 1, func() int {
			return agentsInstall([]string{"--agent", "claude", "--dry-run", root}, w, discard)
		}},
		{"agents-validate", 1, func() int {
			return agentsValidate([]string{"--agent", "claude", root}, w, discard)
		}},

		{"subagents-list", 1, func() int { return subagentsCommand([]string{"list"}, w, discard) }},
		{"subagents-inspect", 1, func() int { return subagentsCommand([]string{"inspect", "claude"}, w, discard) }},
		{"subagents-install", 1, func() int {
			return subagentsInstall([]string{"--agent", "claude", "--dry-run", root}, w, discard)
		}},

		{"integrations-list", 1, func() int { return integrationsCommand([]string{"list"}, w, discard) }},
		{"integrations-inspect", 1, func() int { return integrationsCommand([]string{"inspect", tmplName}, w, discard) }},
		{"integrations-install", 1, func() int {
			return integrationsInstall([]string{"--name", tmplName, "--dry-run", root}, w, discard)
		}},

		{"questions-list", 1, func() int { return questionsCommand([]string{"list", root}, w, discard) }},
		{"questions-show", 1, func() int { return questionsCommand([]string{"show", "q1", root}, w, discard) }},
		{"questions-answer-missing", 1, func() int {
			return questionsCommand([]string{"answer", "--answer", "x", "missing", root}, w, discard)
		}},

		{"rewrite-catalog", 1, func() int { return rewriteCommand([]string{"catalog"}, w, discard) }},
		{"rewrite-suggest", 1, func() int { return rewriteCommand([]string{"suggest", root}, w, discard) }},
		{"rewrite-board", 1, func() int { return rewriteCommand([]string{"board", root}, w, discard) }},
		{"rewrite-plan", 1, func() int { return rewriteCommand([]string{"plan", root}, w, discard) }},
		{"rewrite-handoff-error", 1, func() int {
			return rewriteCommand([]string{"handoff", "--target", "zzz", "--agent", "claude", root}, w, discard)
		}},
		{"rewrite-state-error", 1, func() int {
			return rewriteCommand([]string{"state", "--target", "zzz", "--state", "queued", root}, w, discard)
		}},
		{"rewrite-remove-error", 1, func() int {
			return rewriteCommand([]string{"remove", "--target", "zzz", root}, w, discard)
		}},

		{"skill-list", 1, func() int { return skillCommand([]string{"list"}, w, discard) }},
		{"skill-inspect", 1, func() int { return skillCommand([]string{"inspect", "ctxforge-analyze"}, w, discard) }},
		{"skill-export", 1, func() int { return skillCommand([]string{"export", "--output", zipOut}, w, discard) }},

		{"prompt-show-json", 1, func() int { return promptCommand([]string{"show", "--json", root}, w, discard) }},
		{"prompt-show-text", 1, func() int { return promptCommand([]string{"show", root}, w, discard) }},
	}
	for _, c := range cases {
		runFn(t, c.name, c.want, c.fn)
	}
}

// TestRAGQueryEmitFailure covers the final emitJSON failure after a successful
// embed and store search.
func TestRAGQueryEmitFailure(t *testing.T) {
	srv := stubOllama(t)
	defer srv.Close()
	root := t.TempDir()
	code := ragQuery([]string{
		"--text", "hi",
		"--store", filepath.Join(root, "q.db"),
		"--ollama", srv.URL,
	}, failWriter{}, io.Discard)
	if code != 1 {
		t.Fatalf("rag query emit failure = %d, want 1", code)
	}
}
