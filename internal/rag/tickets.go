package rag

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Ticket hierarchy kinds. An agent uses these labels to tell a container ticket
// (an epic or a parent) from the subtasks that hang under it, without needing
// provider-specific knowledge. Precedence for classification is
// epic > subtask > parent > task.
const (
	KindEpic    = "epic"    // top-level container (Jira/GitLab epic, GitHub issue type, Trello EPIC card)
	KindParent  = "parent"  // a story/issue that has children
	KindSubtask = "subtask" // a child of a parent or epic
	KindTask    = "task"    // no hierarchy detected
)

// kindSignals is the provider-neutral evidence used to classify a ticket.
type kindSignals struct {
	IsEpic   bool   // an explicit epic marker (issue type or label)
	IsTask   bool   // provider marks the item as a child work item (e.g. GitLab "task", Jira sub-task)
	Parent   string // a parent reference already parsed
	Children int    // number of direct children known
}

// classify returns the hierarchy kind for a ticket. The order is deliberate and
// deterministic so an agent can cite exactly which signal produced the result.
func classify(s kindSignals) string {
	switch {
	case s.IsEpic:
		return KindEpic
	case s.Parent != "" || s.IsTask:
		return KindSubtask
	case s.Children > 0:
		return KindParent
	default:
		return KindTask
	}
}

// namedLabel is the {id,name,color} shape GitHub and Trello return for labels.
type namedLabel struct {
	Name string `json:"name"`
}

func namesFromLabels(labels []namedLabel) []string {
	out := make([]string, 0, len(labels))
	for _, l := range labels {
		if l.Name != "" {
			out = append(out, l.Name)
		}
	}
	return out
}

func hasLabel(labels []string, want string) bool {
	for _, l := range labels {
		if strings.EqualFold(strings.TrimSpace(l), want) {
			return true
		}
	}
	return false
}

// hasNameMarker reports whether a ticket title declares a marker such as
// "[EPIC]" or "EPIC:", used by providers without a native epic type.
func hasNameMarker(name, marker string) bool {
	n := strings.ToUpper(strings.TrimSpace(name))
	m := strings.ToUpper(marker)
	return strings.HasPrefix(n, "["+m+"]") || strings.HasPrefix(n, m+":") || strings.HasPrefix(n, m+" ")
}

// markerValue returns the value of a "key: value" line in free text. It lets a
// provider without a native hierarchy (Trello, or a GitHub body) declare one.
func markerValue(text, key string) string {
	prefix := strings.ToLower(key) + ":"
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(line), prefix) {
			v := strings.TrimSpace(line[len(prefix):])
			if i := strings.IndexAny(v, " \t"); i > 0 {
				v = v[:i]
			}
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// splitTicketRef splits "path#id" (for example "owner/repo#42") into its parts.
func splitTicketRef(ref string) (path, id string, err error) {
	hash := strings.LastIndex(ref, "#")
	if hash <= 0 || hash == len(ref)-1 {
		return "", "", fmt.Errorf("ticket ref must look like path#id, got %q", ref)
	}
	return ref[:hash], ref[hash+1:], nil
}

func trailingSegment(u string) string {
	u = strings.TrimRight(u, "/")
	if i := strings.LastIndex(u, "/"); i >= 0 {
		return u[i+1:]
	}
	return u
}

// newTicketDocument builds the normalized Document every ticket connector emits.
// Content leads with the ticket facts; Metadata carries the hierarchy so an
// agent can wire epics, parents and subtasks without guessing.
func newTicketDocument(provider, key, title, body, webURL, state, kind, parent, epic, project string, labels, children []string) *Document {
	meta := map[string]string{
		"provider": provider,
		"key":      key,
		"kind":     kind,
	}
	if state != "" {
		meta["state"] = state
	}
	if webURL != "" {
		meta["url"] = webURL
	}
	if parent != "" {
		meta["parent"] = parent
	}
	if epic != "" {
		meta["epic"] = epic
	}
	if project != "" {
		meta["project"] = project
	}
	if len(labels) > 0 {
		meta["labels"] = strings.Join(labels, ",")
	}
	if len(children) > 0 {
		meta["children"] = strings.Join(children, ",")
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s ticket %s\n", provider, key)
	fmt.Fprintf(&b, "Title: %s\n", title)
	fmt.Fprintf(&b, "Kind: %s\n", kind)
	if project != "" {
		fmt.Fprintf(&b, "Project: %s\n", project)
	}
	if epic != "" {
		fmt.Fprintf(&b, "Epic: %s\n", epic)
	}
	if parent != "" {
		fmt.Fprintf(&b, "Parent: %s\n", parent)
	}
	if state != "" {
		fmt.Fprintf(&b, "State: %s\n", state)
	}
	if body = strings.TrimSpace(body); body != "" {
		b.WriteString("\n")
		b.WriteString(body)
	}

	source := webURL
	if source == "" {
		source = provider + "://" + key
	}
	return &Document{
		ID:        key,
		Source:    source,
		Type:      provider,
		Content:   b.String(),
		Metadata:  meta,
		CreatedAt: time.Now(),
	}
}

// GitHubConnector reads issues from GitHub (or GitHub Enterprise) over the REST API.
type GitHubConnector struct {
	BaseURL string // defaults to https://api.github.com
	Token   string
}

func (c GitHubConnector) base() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return "https://api.github.com"
}

func (c GitHubConnector) get(ctx context.Context, endpoint string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	return httpClient.Do(req)
}

// Verify checks the token against GitHub's authenticated-user endpoint.
func (c GitHubConnector) Verify(ctx context.Context) error {
	if c.Token == "" {
		return fmt.Errorf("github token is required")
	}
	resp, err := c.get(ctx, c.base()+"/user")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("github rejected the token (status %d)", resp.StatusCode)
	}
	return nil
}

// FetchIssue returns a GitHub issue as a Document. ref is "owner/repo#number".
func (c GitHubConnector) FetchIssue(ctx context.Context, ref string) (*Document, error) {
	path, num, err := splitTicketRef(ref)
	if err != nil {
		return nil, err
	}
	parts := strings.SplitN(path, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, fmt.Errorf("github ref must look like owner/repo#123, got %q", ref)
	}
	endpoint := fmt.Sprintf("%s/repos/%s/%s/issues/%s", c.base(), parts[0], parts[1], url.PathEscape(num))
	resp, err := c.get(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github returned status %d for %s", resp.StatusCode, ref)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return parseGitHubIssue(path, raw)
}

func parseGitHubIssue(repo string, raw []byte) (*Document, error) {
	var issue struct {
		Number    int          `json:"number"`
		Title     string       `json:"title"`
		Body      string       `json:"body"`
		State     string       `json:"state"`
		HTMLURL   string       `json:"html_url"`
		Labels    []namedLabel `json:"labels"`
		Type      namedLabel   `json:"type"`
		ParentURL string       `json:"parent_issue_url"`
		SubIssues struct {
			Total int `json:"total"`
		} `json:"sub_issues_summary"`
		PullRequest json.RawMessage `json:"pull_request"`
	}
	if err := json.Unmarshal(raw, &issue); err != nil {
		return nil, fmt.Errorf("decode GitHub issue: %w", err)
	}
	if len(issue.PullRequest) > 0 {
		return nil, fmt.Errorf("%s#%d is a pull request, not an issue", repo, issue.Number)
	}
	labels := namesFromLabels(issue.Labels)
	parent := ""
	if issue.ParentURL != "" {
		parent = trailingSegment(issue.ParentURL)
	}
	isEpic := strings.EqualFold(issue.Type.Name, "Epic") || hasLabel(labels, "epic")
	kind := classify(kindSignals{IsEpic: isEpic, Parent: parent, Children: issue.SubIssues.Total})
	key := fmt.Sprintf("%s#%d", repo, issue.Number)
	return newTicketDocument("github", key, issue.Title, issue.Body, issue.HTMLURL, issue.State, kind, parent, "", repo, labels, nil), nil
}

// GitLabConnector reads issues from GitLab (SaaS or self-managed) over the REST API.
type GitLabConnector struct {
	BaseURL string // defaults to https://gitlab.com
	Token   string
}

func (c GitLabConnector) base() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return "https://gitlab.com"
}

func (c GitLabConnector) get(ctx context.Context, endpoint string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if c.Token != "" {
		req.Header.Set("PRIVATE-TOKEN", c.Token)
	}
	req.Header.Set("Accept", "application/json")
	return httpClient.Do(req)
}

// Verify checks the token against GitLab's authenticated-user endpoint.
func (c GitLabConnector) Verify(ctx context.Context) error {
	if c.Token == "" {
		return fmt.Errorf("gitlab token is required")
	}
	resp, err := c.get(ctx, c.base()+"/api/v4/user")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("gitlab rejected the token (status %d)", resp.StatusCode)
	}
	return nil
}

// FetchIssue returns a GitLab issue as a Document. ref is "group/project#iid".
func (c GitLabConnector) FetchIssue(ctx context.Context, ref string) (*Document, error) {
	path, iid, err := splitTicketRef(ref)
	if err != nil {
		return nil, err
	}
	endpoint := fmt.Sprintf("%s/api/v4/projects/%s/issues/%s", c.base(), url.PathEscape(path), url.PathEscape(iid))
	resp, err := c.get(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gitlab returned status %d for %s", resp.StatusCode, ref)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return parseGitLabIssue(path, raw)
}

func parseGitLabIssue(project string, raw []byte) (*Document, error) {
	var issue struct {
		IID         int      `json:"iid"`
		Title       string   `json:"title"`
		Description string   `json:"description"`
		State       string   `json:"state"`
		WebURL      string   `json:"web_url"`
		Labels      []string `json:"labels"`
		Type        string   `json:"type"` // issue, task, incident, test_case
		Epic        *struct {
			IID int `json:"iid"`
		} `json:"epic"`
	}
	if err := json.Unmarshal(raw, &issue); err != nil {
		return nil, fmt.Errorf("decode GitLab issue: %w", err)
	}
	epic := ""
	if issue.Epic != nil {
		epic = fmt.Sprintf("%s&%d", project, issue.Epic.IID)
	}
	isEpic := strings.EqualFold(issue.Type, "epic") || hasLabel(issue.Labels, "epic")
	isTask := strings.EqualFold(issue.Type, "task")
	kind := classify(kindSignals{IsEpic: isEpic, IsTask: isTask})
	key := fmt.Sprintf("%s#%d", project, issue.IID)
	return newTicketDocument("gitlab", key, issue.Title, issue.Description, issue.WebURL, issue.State, kind, "", epic, project, issue.Labels, nil), nil
}

// TrelloConnector reads cards from Trello over the REST API. Trello has no native
// hierarchy, so an epic marker in the title or an "epic" label, plus an optional
// "Parent: <ref>" line in the description, drive classification.
type TrelloConnector struct {
	BaseURL string // defaults to https://api.trello.com
	Key     string
	Token   string
}

func (c TrelloConnector) base() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return "https://api.trello.com"
}

func (c TrelloConnector) get(ctx context.Context, endpoint string, params url.Values) (*http.Response, error) {
	params.Set("key", c.Key)
	params.Set("token", c.Token)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base()+endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	return httpClient.Do(req)
}

// Verify checks the key/token pair against Trello's authenticated-member endpoint.
func (c TrelloConnector) Verify(ctx context.Context) error {
	if c.Key == "" || c.Token == "" {
		return fmt.Errorf("trello key and token are required")
	}
	resp, err := c.get(ctx, "/1/members/me", url.Values{})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("trello rejected the key and token (status %d)", resp.StatusCode)
	}
	return nil
}

// FetchCard returns a Trello card as a Document.
func (c TrelloConnector) FetchCard(ctx context.Context, cardID string) (*Document, error) {
	if strings.TrimSpace(cardID) == "" {
		return nil, fmt.Errorf("trello card id is required")
	}
	params := url.Values{
		"fields": []string{"name,desc,url,closed,labels,idBoard,idList"},
		"list":   []string{"true"},
		"board":  []string{"true"},
	}
	resp, err := c.get(ctx, "/1/cards/"+url.PathEscape(cardID), params)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("trello returned status %d for %s", resp.StatusCode, cardID)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return parseTrelloCard(raw)
}

func parseTrelloCard(raw []byte) (*Document, error) {
	var card struct {
		ID     string       `json:"id"`
		Name   string       `json:"name"`
		Desc   string       `json:"desc"`
		URL    string       `json:"url"`
		Closed bool         `json:"closed"`
		Labels []namedLabel `json:"labels"`
		Board  struct {
			Name string `json:"name"`
		} `json:"board"`
	}
	if err := json.Unmarshal(raw, &card); err != nil {
		return nil, fmt.Errorf("decode Trello card: %w", err)
	}
	labels := namesFromLabels(card.Labels)
	parent := markerValue(card.Desc, "parent")
	isEpic := hasLabel(labels, "epic") || hasNameMarker(card.Name, "EPIC")
	kind := classify(kindSignals{IsEpic: isEpic, Parent: parent})
	state := "open"
	if card.Closed {
		state = "closed"
	}
	key := "trello:" + card.ID
	return newTicketDocument("trello", key, card.Name, card.Desc, card.URL, state, kind, parent, "", card.Board.Name, labels, nil), nil
}
