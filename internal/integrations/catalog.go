package integrations

import "sort"

// Catalog is the n8n marketplace integrations ctxforge offers as an add-driven
// list. ctxforge implements no connector of its own: n8n owns the connector, its
// credentials and its triggers, so ctxforge only records which n8n node the user
// wired up. This is a curated, offline subset of the n8n integration library
// (https://n8n.io/integrations/), reviewed by hand — the running server never
// calls the marketplace over the network.

// Node is one n8n marketplace integration the user can add.
type Node struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Docs     string `json:"docs"`
}

var catalog = []Node{
	{ID: "code", Name: "Code", Category: "Core", Docs: "https://n8n.io/integrations/code/"},
	{ID: "http-request", Name: "HTTP Request", Category: "Core", Docs: "https://n8n.io/integrations/http-request/"},
	{ID: "schedule-trigger", Name: "Schedule Trigger", Category: "Core", Docs: "https://n8n.io/integrations/schedule-trigger/"},
	{ID: "webhook", Name: "Webhook", Category: "Core", Docs: "https://n8n.io/integrations/webhook/"},

	{ID: "discord", Name: "Discord", Category: "Communication", Docs: "https://n8n.io/integrations/discord/"},
	{ID: "gmail", Name: "Gmail", Category: "Communication", Docs: "https://n8n.io/integrations/gmail/"},
	{ID: "microsoft-teams", Name: "Microsoft Teams", Category: "Communication", Docs: "https://n8n.io/integrations/microsoft-teams/"},
	{ID: "slack", Name: "Slack", Category: "Communication", Docs: "https://n8n.io/integrations/slack/"},
	{ID: "telegram", Name: "Telegram", Category: "Communication", Docs: "https://n8n.io/integrations/telegram/"},

	{ID: "airtable", Name: "Airtable", Category: "Productivity", Docs: "https://n8n.io/integrations/airtable/"},
	{ID: "google-calendar", Name: "Google Calendar", Category: "Productivity", Docs: "https://n8n.io/integrations/google-calendar/"},
	{ID: "google-drive", Name: "Google Drive", Category: "Productivity", Docs: "https://n8n.io/integrations/google-drive/"},
	{ID: "google-sheets", Name: "Google Sheets", Category: "Productivity", Docs: "https://n8n.io/integrations/google-sheets/"},
	{ID: "microsoft-excel", Name: "Microsoft Excel", Category: "Productivity", Docs: "https://n8n.io/integrations/microsoft-excel/"},
	{ID: "notion", Name: "Notion", Category: "Productivity", Docs: "https://n8n.io/integrations/notion/"},

	{ID: "mongodb", Name: "MongoDB", Category: "Database", Docs: "https://n8n.io/integrations/mongodb/"},
	{ID: "mysql", Name: "MySQL", Category: "Database", Docs: "https://n8n.io/integrations/mysql/"},
	{ID: "postgres", Name: "Postgres", Category: "Database", Docs: "https://n8n.io/integrations/postgres/"},
	{ID: "redis", Name: "Redis", Category: "Database", Docs: "https://n8n.io/integrations/redis/"},
	{ID: "supabase", Name: "Supabase", Category: "Database", Docs: "https://n8n.io/integrations/supabase/"},

	{ID: "github", Name: "GitHub", Category: "Developer Tools", Docs: "https://n8n.io/integrations/github/"},
	{ID: "gitlab", Name: "GitLab", Category: "Developer Tools", Docs: "https://n8n.io/integrations/gitlab/"},
	{ID: "jira-software", Name: "Jira Software", Category: "Developer Tools", Docs: "https://n8n.io/integrations/jira-software/"},
	{ID: "linear", Name: "Linear", Category: "Developer Tools", Docs: "https://n8n.io/integrations/linear/"},

	{ID: "hubspot", Name: "HubSpot", Category: "CRM & Sales", Docs: "https://n8n.io/integrations/hubspot/"},
	{ID: "pipedrive", Name: "Pipedrive", Category: "CRM & Sales", Docs: "https://n8n.io/integrations/pipedrive/"},
	{ID: "salesforce", Name: "Salesforce", Category: "CRM & Sales", Docs: "https://n8n.io/integrations/salesforce/"},
	{ID: "stripe", Name: "Stripe", Category: "CRM & Sales", Docs: "https://n8n.io/integrations/stripe/"},

	{ID: "anthropic", Name: "Anthropic", Category: "AI", Docs: "https://n8n.io/integrations/anthropic/"},
	{ID: "openai", Name: "OpenAI", Category: "AI", Docs: "https://n8n.io/integrations/openai/"},

	{ID: "aws-s3", Name: "AWS S3", Category: "Cloud & Storage", Docs: "https://n8n.io/integrations/aws-s3/"},
	{ID: "dropbox", Name: "Dropbox", Category: "Cloud & Storage", Docs: "https://n8n.io/integrations/dropbox/"},
	{ID: "google-cloud-storage", Name: "Google Cloud Storage", Category: "Cloud & Storage", Docs: "https://n8n.io/integrations/google-cloud-storage/"},

	{ID: "asana", Name: "Asana", Category: "Project Management", Docs: "https://n8n.io/integrations/asana/"},
	{ID: "clickup", Name: "ClickUp", Category: "Project Management", Docs: "https://n8n.io/integrations/clickup/"},
	{ID: "confluence", Name: "Confluence", Category: "Project Management", Docs: "https://n8n.io/integrations/confluence/"},
	{ID: "trello", Name: "Trello", Category: "Project Management", Docs: "https://n8n.io/integrations/trello/"},
}

// Catalog returns the curated n8n integration list, ordered by category then
// name so the UI shows a stable, grouped list.
func Catalog() []Node {
	out := append([]Node(nil), catalog...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// NodeByID finds a catalog node by its id.
func NodeByID(id string) (Node, bool) {
	for _, n := range catalog {
		if n.ID == id {
			return n, true
		}
	}
	return Node{}, false
}
