package rag

import (
	"testing"
)

func TestClassifyPrecedence(t *testing.T) {
	cases := []struct {
		name string
		sig  kindSignals
		want string
	}{
		{"epic wins over children", kindSignals{IsEpic: true, Children: 5}, KindEpic},
		{"parent ref makes subtask", kindSignals{Parent: "PROJ-1"}, KindSubtask},
		{"provider task marker makes subtask", kindSignals{IsTask: true}, KindSubtask},
		{"children make parent", kindSignals{Children: 2}, KindParent},
		{"no signals is task", kindSignals{}, KindTask},
		{"epic beats parent", kindSignals{IsEpic: true, Children: 3, Parent: "X"}, KindEpic},
		{"subtask beats parent", kindSignals{Parent: "X", Children: 3}, KindSubtask},
	}
	for _, c := range cases {
		if got := classify(c.sig); got != c.want {
			t.Errorf("%s: classify = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSplitTicketRef(t *testing.T) {
	path, id, err := splitTicketRef("owner/repo#42")
	if err != nil || path != "owner/repo" || id != "42" {
		t.Fatalf("unexpected split: %q %q %v", path, id, err)
	}
	if _, _, err := splitTicketRef("no-hash"); err == nil {
		t.Fatal("expected error for ref without #")
	}
	if _, _, err := splitTicketRef("owner/repo#"); err == nil {
		t.Fatal("expected error for empty id")
	}
}

func TestMarkerValue(t *testing.T) {
	desc := "Some description\nParent: PROJ-99\nMore text"
	if got := markerValue(desc, "parent"); got != "PROJ-99" {
		t.Fatalf("markerValue = %q, want PROJ-99", got)
	}
	if got := markerValue(desc, "epic"); got != "" {
		t.Fatalf("markerValue for missing key = %q, want empty", got)
	}
}

func TestParseGitHubIssueEpic(t *testing.T) {
	raw := []byte(`{
		"number": 10, "title": "Big epic", "state": "open",
		"html_url": "https://github.com/o/r/issues/10",
		"type": {"name": "Epic"},
		"sub_issues_summary": {"total": 4},
		"labels": [{"name": "roadmap"}]
	}`)
	doc, err := parseGitHubIssue("o/r", raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.Metadata["kind"] != KindEpic {
		t.Fatalf("kind = %q, want epic", doc.Metadata["kind"])
	}
	if doc.Metadata["provider"] != "github" || doc.ID != "o/r#10" {
		t.Fatalf("unexpected identity: %+v", doc.Metadata)
	}
}

func TestParseGitHubIssueSubtask(t *testing.T) {
	raw := []byte(`{
		"number": 11, "title": "Child task", "state": "open",
		"html_url": "https://github.com/o/r/issues/11",
		"parent_issue_url": "https://api.github.com/repos/o/r/issues/10"
	}`)
	doc, err := parseGitHubIssue("o/r", raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.Metadata["kind"] != KindSubtask || doc.Metadata["parent"] != "10" {
		t.Fatalf("expected subtask of 10, got %+v", doc.Metadata)
	}
}

func TestParseGitHubIssueParent(t *testing.T) {
	raw := []byte(`{"number": 12, "title": "Story with children", "sub_issues_summary": {"total": 3}}`)
	doc, err := parseGitHubIssue("o/r", raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.Metadata["kind"] != KindParent {
		t.Fatalf("kind = %q, want parent", doc.Metadata["kind"])
	}
}

func TestParseGitHubIssueRejectsPullRequest(t *testing.T) {
	raw := []byte(`{"number": 13, "title": "PR", "pull_request": {"url": "x"}}`)
	if _, err := parseGitHubIssue("o/r", raw); err == nil {
		t.Fatal("expected pull requests to be rejected")
	}
}

func TestParseGitLabIssueTask(t *testing.T) {
	raw := []byte(`{
		"iid": 7, "title": "Do the thing", "state": "opened",
		"web_url": "https://gitlab.com/g/p/-/issues/7",
		"type": "task",
		"epic": {"iid": 3},
		"labels": ["backend"]
	}`)
	doc, err := parseGitLabIssue("g/p", raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.Metadata["kind"] != KindSubtask {
		t.Fatalf("kind = %q, want subtask for a GitLab task", doc.Metadata["kind"])
	}
	if doc.Metadata["epic"] != "g/p&3" {
		t.Fatalf("epic = %q, want g/p&3", doc.Metadata["epic"])
	}
	if doc.ID != "g/p#7" {
		t.Fatalf("id = %q, want g/p#7", doc.ID)
	}
}

func TestParseGitLabIssueEpicLabel(t *testing.T) {
	raw := []byte(`{"iid": 1, "title": "Theme", "state": "opened", "labels": ["Epic"]}`)
	doc, err := parseGitLabIssue("g/p", raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.Metadata["kind"] != KindEpic {
		t.Fatalf("kind = %q, want epic", doc.Metadata["kind"])
	}
}

func TestParseTrelloCardEpic(t *testing.T) {
	raw := []byte(`{
		"id": "abc123", "name": "EPIC: Platform rewrite", "desc": "umbrella",
		"url": "https://trello.com/c/abc123", "closed": false,
		"labels": [{"name": "Roadmap"}],
		"board": {"name": "Delivery"}
	}`)
	doc, err := parseTrelloCard(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.Metadata["kind"] != KindEpic {
		t.Fatalf("kind = %q, want epic", doc.Metadata["kind"])
	}
	if doc.Metadata["project"] != "Delivery" {
		t.Fatalf("project = %q, want Delivery", doc.Metadata["project"])
	}
}

func TestParseTrelloCardSubtask(t *testing.T) {
	raw := []byte(`{
		"id": "def456", "name": "Wire the API", "desc": "Parent: abc123",
		"url": "https://trello.com/c/def456", "closed": true
	}`)
	doc, err := parseTrelloCard(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.Metadata["kind"] != KindSubtask || doc.Metadata["parent"] != "abc123" {
		t.Fatalf("expected subtask of abc123, got %+v", doc.Metadata)
	}
	if doc.Metadata["state"] != "closed" {
		t.Fatalf("state = %q, want closed", doc.Metadata["state"])
	}
}
