package skills

import (
	"strings"
	"testing"
)

func TestSkill(t *testing.T) {
	if !strings.Contains(string(Analyze), "name: ctxforge-analyze") || !strings.Contains(string(Analyze), ".ai-context/") {
		t.Fatal("invalid embedded skill")
	}
}
