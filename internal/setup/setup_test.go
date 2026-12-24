package setup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tsiract/ctxforge/internal/agent"
)

// TestRunInitializesAndIsIdempotent proves the preparation steps are repeatable:
// the first run installs the skill and records the setup, a second run finds the
// skill already current, and the record survives on disk.
func TestRunInitializesAndIsIdempotent(t *testing.T) {
	root := t.TempDir()
	a, ok := agent.Find("claude")
	if !ok {
		t.Fatal("claude adapter missing from the registry")
	}

	if _, err := Load(root); err == nil {
		t.Fatal("Load must fail before the project is initialized")
	}

	res, err := Run(root, a, "test-version")
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if !res.SkillCreated || res.Agent != "claude" {
		t.Fatalf("unexpected first run: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "skills", "ctxforge-analyze", "SKILL.md")); err != nil {
		t.Fatalf("skill not installed: %v", err)
	}

	rec, err := Load(root)
	if err != nil {
		t.Fatalf("load after run: %v", err)
	}
	if rec.Agent != "claude" || rec.Version != "test-version" || rec.Schema != 1 {
		t.Fatalf("unexpected record: %+v", rec)
	}

	// The second run changes nothing: the skill is already current.
	res2, err := Run(root, a, "test-version")
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if res2.SkillCreated {
		t.Fatalf("second run should find the skill current: %+v", res2)
	}
}
