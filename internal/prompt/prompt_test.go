package prompt

import (
	"strings"
	"testing"
)

func TestForKnownTools(t *testing.T) {
	for _, id := range []string{"claude", "copilot", "cursor", "codex"} {
		tool := For(id)
		if tool.ID != id {
			t.Errorf("For(%q).ID = %q, want %q", id, tool.ID, id)
		}
		if strings.TrimSpace(tool.Label) == "" {
			t.Errorf("For(%q).Label is empty", id)
		}
		if strings.TrimSpace(tool.Lead) == "" {
			t.Errorf("For(%q).Lead is empty", id)
		}
		if strings.TrimSpace(tool.InstructionsFile) == "" {
			t.Errorf("For(%q).InstructionsFile is empty", id)
		}
		if !strings.HasSuffix(tool.SkillsDir, "/skills/") {
			t.Errorf("For(%q).SkillsDir = %q, want a /skills/ suffix", id, tool.SkillsDir)
		}
		if len(tool.Features) == 0 {
			t.Errorf("For(%q).Features is empty", id)
		}
	}
}

func TestForDerivesSkillsDirFromRegistry(t *testing.T) {
	cases := map[string]string{
		"claude":  ".claude/skills/",
		"copilot": ".github/skills/",
		"cursor":  ".cursor/skills/",
		"codex":   ".agents/skills/",
	}
	for id, want := range cases {
		if got := For(id).SkillsDir; got != want {
			t.Errorf("For(%q).SkillsDir = %q, want %q", id, got, want)
		}
	}
}

func TestGenerateNonEmpty(t *testing.T) {
	for _, id := range []string{"claude", "copilot", "cursor", "codex"} {
		got := Generate(id, "/tmp/project")
		if strings.TrimSpace(got) == "" {
			t.Fatalf("Generate(%q) is empty", id)
		}
		for _, want := range []string{"# Context Forge", "ctxforge-analyze", "/tmp/project"} {
			if !strings.Contains(got, want) {
				t.Errorf("Generate(%q) missing %q:\n%s", id, want, got)
			}
		}
	}
}

func TestGenerateWithoutRoot(t *testing.T) {
	got := Generate("claude", "")
	if strings.Contains(got, "Repository root:") {
		t.Fatalf("Generate with an empty root should not print a root:\n%s", got)
	}
	if !strings.Contains(got, "# Context Forge") {
		t.Fatalf("Generate with an empty root lost its heading:\n%s", got)
	}
}

func TestForUnknownToolFallsBackToGeneric(t *testing.T) {
	tool := For("nonexistent-tool")
	if tool.ID != "nonexistent-tool" {
		t.Fatalf("For(unknown).ID = %q, want the id echoed back", tool.ID)
	}
	if strings.TrimSpace(tool.Lead) == "" || len(tool.Features) == 0 {
		t.Fatalf("For(unknown) did not produce a usable generic profile: %+v", tool)
	}
	if strings.TrimSpace(Generate("nonexistent-tool", "")) == "" {
		t.Fatal("Generate for an unknown tool produced an empty prompt")
	}
}
