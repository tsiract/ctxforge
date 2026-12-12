package rag

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// httpClient is shared by the Atlassian connectors with a bounded timeout.
var httpClient = &http.Client{Timeout: 30 * time.Second}

// atlassianAuth carries basic-auth credentials for Jira or Confluence.
type atlassianAuth struct {
	BaseURL string
	Email   string
	Token   string
}

func (a atlassianAuth) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(a.Email, a.Token)
	req.Header.Set("Accept", "application/json")
	return httpClient.Do(req)
}

// JiraConnector reads issues from a Jira Cloud instance.
type JiraConnector struct {
	BaseURL  string
	Email    string
	APIToken string
}

func (c JiraConnector) auth() atlassianAuth {
	return atlassianAuth{BaseURL: c.BaseURL, Email: c.Email, Token: c.APIToken}
}

// Verify checks that the credentials are accepted.
func (c JiraConnector) Verify(ctx context.Context) error {
	if c.BaseURL == "" || c.APIToken == "" {
		return fmt.Errorf("Jira base URL and token are required")
	}
	resp, err := c.auth().get(ctx, strings.TrimRight(c.BaseURL, "/")+"/rest/api/3/myself")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Jira rejected the credentials (status %d)", resp.StatusCode)
	}
	return nil
}

// FetchIssue returns a Jira issue as a Document.
func (c JiraConnector) FetchIssue(ctx context.Context, key string) (*Document, error) {
	url := strings.TrimRight(c.BaseURL, "/") + "/rest/api/3/issue/" + key
	resp, err := c.auth().get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Jira returned status %d for %s", resp.StatusCode, key)
	}
	var data struct {
		Fields struct {
			Summary     string          `json:"summary"`
			Description json.RawMessage `json:"description"`
			IssueType   struct {
				Name string `json:"name"`
			} `json:"issuetype"`
			Status struct {
				Name string `json:"name"`
			} `json:"status"`
			Labels []string `json:"labels"`
			Parent *struct {
				Key    string `json:"key"`
				Fields struct {
					IssueType struct {
						Name string `json:"name"`
					} `json:"issuetype"`
				} `json:"fields"`
			} `json:"parent"`
		} `json:"fields"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	description := flattenADF(data.Fields.Description)
	project := key
	if i := strings.Index(key, "-"); i > 0 {
		project = key[:i]
	}

	isEpic := strings.EqualFold(data.Fields.IssueType.Name, "Epic")
	isSubtask := strings.EqualFold(data.Fields.IssueType.Name, "Sub-task") || strings.EqualFold(data.Fields.IssueType.Name, "Subtask")
	parent, epic := "", ""
	if data.Fields.Parent != nil {
		if strings.EqualFold(data.Fields.Parent.Fields.IssueType.Name, "Epic") {
			epic = data.Fields.Parent.Key
		} else {
			parent = data.Fields.Parent.Key
		}
	}
	kind := classify(kindSignals{IsEpic: isEpic, IsTask: isSubtask, Parent: parent})
	return newTicketDocument("jira", key, data.Fields.Summary, description, url, data.Fields.Status.Name, kind, parent, epic, project, data.Fields.Labels, nil), nil
}

// flattenADF renders Jira's Atlassian Document Format into plain text. Plain
// strings pass through unchanged.
func flattenADF(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var node any
	if json.Unmarshal(raw, &node) != nil {
		return ""
	}
	var b strings.Builder
	walkADF(node, &b)
	return strings.TrimSpace(b.String())
}

func walkADF(node any, b *strings.Builder) {
	switch n := node.(type) {
	case map[string]any:
		if t, ok := n["type"].(string); ok && (t == "paragraph" || t == "heading") {
			defer b.WriteString("\n")
		}
		if text, ok := n["text"].(string); ok {
			b.WriteString(text)
		}
		if content, ok := n["content"].([]any); ok {
			for _, child := range content {
				walkADF(child, b)
			}
		}
	case []any:
		for _, child := range n {
			walkADF(child, b)
		}
	}
}

// ConfluenceConnector reads pages from a Confluence Cloud instance.
type ConfluenceConnector struct {
	BaseURL  string
	Email    string
	APIToken string
}

func (c ConfluenceConnector) auth() atlassianAuth {
	return atlassianAuth{BaseURL: c.BaseURL, Email: c.Email, Token: c.APIToken}
}

// Verify checks that the credentials are accepted.
func (c ConfluenceConnector) Verify(ctx context.Context) error {
	if c.BaseURL == "" || c.APIToken == "" {
		return fmt.Errorf("Confluence base URL and token are required")
	}
	resp, err := c.auth().get(ctx, strings.TrimRight(c.BaseURL, "/")+"/wiki/rest/api/user/current")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Confluence rejected the credentials (status %d)", resp.StatusCode)
	}
	return nil
}

// FetchPage returns a Confluence page as a Document.
func (c ConfluenceConnector) FetchPage(ctx context.Context, pageID string) (*Document, error) {
	url := strings.TrimRight(c.BaseURL, "/") + "/wiki/api/v2/pages/" + pageID + "?body-format=storage"
	resp, err := c.auth().get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Confluence returned status %d for %s", resp.StatusCode, pageID)
	}
	var data struct {
		Title string `json:"title"`
		Body  struct {
			Storage struct {
				Value string `json:"value"`
			} `json:"storage"`
		} `json:"body"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	return &Document{
		ID:        pageID,
		Source:    url,
		Type:      "confluence",
		Content:   fmt.Sprintf("Page %s: %s\n\n%s", pageID, data.Title, stripHTML(data.Body.Storage.Value)),
		CreatedAt: time.Now(),
	}, nil
}

// stripHTML removes tags from Confluence storage-format HTML, keeping text.
func stripHTML(s string) string {
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch {
		case r == '<':
			depth++
		case r == '>':
			if depth > 0 {
				depth--
			}
		case depth == 0:
			b.WriteRune(r)
		}
	}
	// collapse runs of blank lines
	lines := strings.Split(b.String(), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if t := strings.TrimSpace(line); t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, "\n")
}
