package rewrite

import (
	"os"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/inventory"
)

// TestBriefIncludesInventoryDecisions: a picked-up ticket's BRIEF.md carries the
// inventory's service decisions, so the agent replacing the project knows how
// each third-party service is meant to change.
func TestBriefIncludesInventoryDecisions(t *testing.T) {
	root := t.TempDir()
	if _, err := inventory.Upsert(root, inventory.Entry{
		Service:     "Mailgun",
		Replacement: "AWS SES",
		Note:        "Use AWS SES instead",
	}); err != nil {
		t.Fatalf("seed inventory: %v", err)
	}
	if _, err := AddCard(root, allOffered(), "rust", ""); err != nil {
		t.Fatalf("add card: %v", err)
	}
	if _, err := MoveCard(root, "rust", ColumnTodo); err != nil {
		t.Fatalf("move to todo: %v", err)
	}
	_, sc, err := PickUp(root, allOffered(), "rust", "claude")
	if err != nil {
		t.Fatalf("pick up: %v", err)
	}
	data, err := os.ReadFile(sc.Brief)
	if err != nil {
		t.Fatalf("read brief: %v", err)
	}
	brief := string(data)
	if !strings.Contains(brief, "Service decisions") {
		t.Fatalf("brief missing the service decisions section:\n%s", brief)
	}
	if !strings.Contains(brief, "AWS SES") {
		t.Fatalf("brief missing the replacement:\n%s", brief)
	}
}
