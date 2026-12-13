package questions

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListMissingDirIsEmpty(t *testing.T) {
	root := t.TempDir()
	got, err := List(root)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("want empty list, got %d", len(got))
	}
}

func TestAddThenAnswer(t *testing.T) {
	root := t.TempDir()
	added, err := Add(root, Question{
		ID:       "q-001",
		Question: "Which auth provider backs the login flow?",
		Why:      "Rebuild cannot reproduce login without it.",
		Priority: "blocking",
		Affects:  "authentication",
	})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if added.Status != "open" {
		t.Fatalf("new question should be open, got %q", added.Status)
	}

	// The analysis owns creation: adding the same id again must not replace it.
	if _, err := Add(root, Question{ID: "q-001", Question: "different"}); err == nil {
		t.Fatal("re-adding an existing id should fail rather than overwrite")
	}

	got, err := Get(root, "q-001")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Question != "Which auth provider backs the login flow?" {
		t.Fatalf("question text lost: %q", got.Question)
	}
	if got.Why != "Rebuild cannot reproduce login without it." {
		t.Fatalf("why lost: %q", got.Why)
	}

	answered, err := Answer(root, "q-001", "OIDC against the internal IdP.", "Platform team", "")
	if err != nil {
		t.Fatalf("Answer: %v", err)
	}
	if answered.Status != "answered" || answered.Answer == "" || answered.Date == "" {
		t.Fatalf("answer not recorded: %+v", answered)
	}

	all, err := List(root)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(all) != 1 || all[0].Answer != "OIDC against the internal IdP." {
		t.Fatalf("list did not reflect the answer: %+v", all)
	}
}

func TestAnswerRequiresExistingQuestion(t *testing.T) {
	if _, err := Answer(t.TempDir(), "missing", "text", "", ""); err == nil {
		t.Fatal("answering a missing question should fail")
	}
	if _, err := Answer(t.TempDir(), "x", "   ", "", ""); err == nil {
		t.Fatal("an empty answer should fail")
	}
}

func TestSanitizeIDRejectsTraversal(t *testing.T) {
	for _, bad := range []string{"", "..", "../etc/passwd", "a/b", "a\\b", "q 1"} {
		if _, err := Add(t.TempDir(), Question{ID: bad, Question: "q"}); err == nil {
			t.Fatalf("id %q should be rejected", bad)
		}
	}
}

func TestParseHandwrittenFile(t *testing.T) {
	root := t.TempDir()
	dir := Dir(root)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := "---\nid: q-002\nstatus: open\npriority: optional\naffects: billing\n---\n\n" +
		"## Question\nIs the nightly job idempotent?\n\n## Why it matters\nDuplicates corrupt invoices.\n\n## Answer\n\n"
	if err := os.WriteFile(filepath.Join(dir, "q-002.md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	q, err := Get(root, "q-002")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if q.ID != "q-002" || q.Status != "open" || q.Affects != "billing" {
		t.Fatalf("frontmatter not parsed: %+v", q)
	}
	if q.Question != "Is the nightly job idempotent?" || q.Why != "Duplicates corrupt invoices." {
		t.Fatalf("sections not parsed: %q / %q", q.Question, q.Why)
	}
}
