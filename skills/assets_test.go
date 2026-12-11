package skills

import (
	"regexp"
	"strings"
	"testing"
)

func TestSkillBundleLinksAndScope(t *testing.T) {
	files, err := Files()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 9 {
		t.Fatalf("expected skill and eight references, got %d", len(files))
	}
	skill := string(files["SKILL.md"])
	for _, phrase := range []string{"name: ctxforge-analyze", "without seeing or translating the original code", ".ai-context/", "developer-confirmed", "unknown"} {
		if !strings.Contains(skill, phrase) {
			t.Errorf("missing %q", phrase)
		}
	}
	refs := regexp.MustCompile("`(references/[^`]+\\.md)`").FindAllStringSubmatch(skill, -1)
	seen := map[string]bool{}
	for _, r := range refs {
		seen[r[1]] = true
	}
	if len(seen) != 8 {
		t.Fatalf("expected eight unique links, got %d", len(seen))
	}
	for _, ref := range refs {
		if len(files[ref[1]]) < 500 {
			t.Errorf("missing or short reference %s", ref[1])
		}
	}
}
