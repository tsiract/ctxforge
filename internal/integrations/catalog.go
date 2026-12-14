package integrations

import "sort"

// Catalog is the n8n marketplace integrations ctxforge offers as a toggle list.
// ctxforge implements no connector of its own: n8n owns the connector, its
// credentials and its triggers, so ctxforge only records which n8n node the user
// enabled and the parameters it needs. This is a curated, offline subset of the
// n8n integration library (https://n8n.io/integrations/), reviewed by hand — the
// running server never calls the marketplace over the network.

// Param types the UI knows how to render.
const (
	ParamText     = "text"
	ParamURL      = "url"
	ParamNumber   = "number"
	ParamPassword = "password"
	ParamSelect   = "select"
)

// Param is one field a catalog node needs. Each service declares its own
// parameters, so the UI renders a typed form (a real field per parameter)
// instead of free-form key/value rows the user has to guess at.
type Param struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Required    bool     `json:"required,omitempty"`
	Secret      bool     `json:"secret,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Options     []string `json:"options,omitempty"`
	Help        string   `json:"help,omitempty"`
}

// Node is one n8n marketplace integration the user can enable.
type Node struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Category string  `json:"category"`
	Docs     string  `json:"docs"`
	Params   []Param `json:"params"`
}

// Parameter sets. Naming a slice keeps the catalog table readable and lets two
// nodes share a field list without copy-paste drift.
var (
	atlassianParams = func(project string) []Param {
		return []Param{
			{Key: "host", Label: "Site URL", Type: ParamURL, Required: true, Placeholder: "https://your-domain.atlassian.net"},
			{Key: "email", Label: "Email", Type: ParamText, Required: true, Placeholder: "you@example.com"},
			{Key: "apiToken", Label: "API token", Type: ParamPassword, Required: true, Secret: true},
			{Key: project, Label: projectLabel(project), Type: ParamText},
		}
	}
	sqlParams = func(defaultPort string) []Param {
		return []Param{
			{Key: "host", Label: "Host", Type: ParamText, Required: true, Placeholder: "localhost"},
			{Key: "port", Label: "Port", Type: ParamNumber, Placeholder: defaultPort},
			{Key: "database", Label: "Database", Type: ParamText, Required: true},
			{Key: "user", Label: "User", Type: ParamText, Required: true},
			{Key: "password", Label: "Password", Type: ParamPassword, Secret: true},
			{Key: "ssl", Label: "SSL", Type: ParamSelect, Options: []string{"disable", "require"}},
		}
	}
	googleOAuth = func(extra Param) []Param {
		return []Param{
			{Key: "clientId", Label: "Client ID", Type: ParamText, Required: true},
			{Key: "clientSecret", Label: "Client secret", Type: ParamPassword, Required: true, Secret: true},
			extra,
		}
	}
)

func projectLabel(key string) string {
	switch key {
	case "projectKey":
		return "Project key"
	case "spaceKey":
		return "Space key"
	default:
		return key
	}
}

var catalog = []Node{
	{ID: "code", Name: "Code", Category: "Core", Docs: "https://n8n.io/integrations/code/"},
	{ID: "http-request", Name: "HTTP Request", Category: "Core", Docs: "https://n8n.io/integrations/http-request/", Params: []Param{
		{Key: "url", Label: "URL", Type: ParamURL, Required: true},
		{Key: "method", Label: "Method", Type: ParamSelect, Options: []string{"GET", "POST", "PUT", "PATCH", "DELETE"}},
		{Key: "authentication", Label: "Authentication", Type: ParamSelect, Options: []string{"none", "basic", "bearer"}},
	}},
	{ID: "schedule-trigger", Name: "Schedule Trigger", Category: "Core", Docs: "https://n8n.io/integrations/schedule-trigger/", Params: []Param{
		{Key: "cronExpression", Label: "Cron expression", Type: ParamText, Required: true, Placeholder: "0 * * * *", Help: "When the workflow runs, in cron syntax."},
	}},
	{ID: "webhook", Name: "Webhook", Category: "Core", Docs: "https://n8n.io/integrations/webhook/", Params: []Param{
		{Key: "path", Label: "Path", Type: ParamText, Required: true, Placeholder: "/my-webhook"},
		{Key: "httpMethod", Label: "Method", Type: ParamSelect, Options: []string{"GET", "POST"}},
	}},

	{ID: "discord", Name: "Discord", Category: "Communication", Docs: "https://n8n.io/integrations/discord/", Params: []Param{
		{Key: "webhookUrl", Label: "Webhook URL", Type: ParamPassword, Required: true, Secret: true},
	}},
	{ID: "gmail", Name: "Gmail", Category: "Communication", Docs: "https://n8n.io/integrations/gmail/", Params: []Param{
		{Key: "email", Label: "Email", Type: ParamText, Required: true, Placeholder: "you@gmail.com"},
		{Key: "clientId", Label: "Client ID", Type: ParamText},
		{Key: "clientSecret", Label: "Client secret", Type: ParamPassword, Secret: true},
	}},
	{ID: "microsoft-teams", Name: "Microsoft Teams", Category: "Communication", Docs: "https://n8n.io/integrations/microsoft-teams/", Params: []Param{
		{Key: "webhookUrl", Label: "Webhook URL", Type: ParamPassword, Required: true, Secret: true},
	}},
	{ID: "slack", Name: "Slack", Category: "Communication", Docs: "https://n8n.io/integrations/slack/", Params: []Param{
		{Key: "botToken", Label: "Bot token", Type: ParamPassword, Required: true, Secret: true, Placeholder: "xoxb-…"},
		{Key: "channel", Label: "Channel", Type: ParamText, Placeholder: "#general"},
	}},
	{ID: "telegram", Name: "Telegram", Category: "Communication", Docs: "https://n8n.io/integrations/telegram/", Params: []Param{
		{Key: "botToken", Label: "Bot token", Type: ParamPassword, Required: true, Secret: true},
		{Key: "chatId", Label: "Chat id", Type: ParamText, Required: true},
	}},

	{ID: "airtable", Name: "Airtable", Category: "Productivity", Docs: "https://n8n.io/integrations/airtable/", Params: []Param{
		{Key: "apiKey", Label: "API key", Type: ParamPassword, Required: true, Secret: true},
		{Key: "baseId", Label: "Base id", Type: ParamText, Required: true, Placeholder: "app…"},
		{Key: "tableId", Label: "Table", Type: ParamText},
	}},
	{ID: "google-calendar", Name: "Google Calendar", Category: "Productivity", Docs: "https://n8n.io/integrations/google-calendar/", Params: googleOAuth(Param{Key: "calendarId", Label: "Calendar id", Type: ParamText, Placeholder: "primary"})},
	{ID: "google-drive", Name: "Google Drive", Category: "Productivity", Docs: "https://n8n.io/integrations/google-drive/", Params: googleOAuth(Param{Key: "folderId", Label: "Folder id", Type: ParamText})},
	{ID: "google-sheets", Name: "Google Sheets", Category: "Productivity", Docs: "https://n8n.io/integrations/google-sheets/", Params: googleOAuth(Param{Key: "spreadsheetId", Label: "Spreadsheet id", Type: ParamText, Required: true})},
	{ID: "microsoft-excel", Name: "Microsoft Excel", Category: "Productivity", Docs: "https://n8n.io/integrations/microsoft-excel/", Params: []Param{
		{Key: "clientId", Label: "Client ID", Type: ParamText, Required: true},
		{Key: "clientSecret", Label: "Client secret", Type: ParamPassword, Required: true, Secret: true},
		{Key: "workbookId", Label: "Workbook id", Type: ParamText},
	}},
	{ID: "notion", Name: "Notion", Category: "Productivity", Docs: "https://n8n.io/integrations/notion/", Params: []Param{
		{Key: "apiKey", Label: "Internal integration token", Type: ParamPassword, Required: true, Secret: true, Placeholder: "secret_…"},
		{Key: "databaseId", Label: "Database id", Type: ParamText},
	}},

	{ID: "mongodb", Name: "MongoDB", Category: "Database", Docs: "https://n8n.io/integrations/mongodb/", Params: []Param{
		{Key: "connectionString", Label: "Connection string", Type: ParamPassword, Required: true, Secret: true, Placeholder: "mongodb://user:pass@host:27017"},
		{Key: "database", Label: "Database", Type: ParamText, Required: true},
		{Key: "collection", Label: "Collection", Type: ParamText},
	}},
	{ID: "mysql", Name: "MySQL", Category: "Database", Docs: "https://n8n.io/integrations/mysql/", Params: sqlParams("3306")},
	{ID: "postgres", Name: "Postgres", Category: "Database", Docs: "https://n8n.io/integrations/postgres/", Params: sqlParams("5432")},
	{ID: "redis", Name: "Redis", Category: "Database", Docs: "https://n8n.io/integrations/redis/", Params: []Param{
		{Key: "host", Label: "Host", Type: ParamText, Required: true, Placeholder: "localhost"},
		{Key: "port", Label: "Port", Type: ParamNumber, Placeholder: "6379"},
		{Key: "password", Label: "Password", Type: ParamPassword, Secret: true},
		{Key: "db", Label: "Database number", Type: ParamNumber},
	}},
	{ID: "supabase", Name: "Supabase", Category: "Database", Docs: "https://n8n.io/integrations/supabase/", Params: []Param{
		{Key: "host", Label: "Project URL", Type: ParamURL, Required: true, Placeholder: "https://xyz.supabase.co"},
		{Key: "serviceRoleKey", Label: "Service role key", Type: ParamPassword, Required: true, Secret: true},
	}},

	{ID: "github", Name: "GitHub", Category: "Developer Tools", Docs: "https://n8n.io/integrations/github/", Params: []Param{
		{Key: "token", Label: "Access token", Type: ParamPassword, Required: true, Secret: true, Placeholder: "ghp_…"},
		{Key: "owner", Label: "Owner", Type: ParamText},
		{Key: "repo", Label: "Repository", Type: ParamText},
	}},
	{ID: "gitlab", Name: "GitLab", Category: "Developer Tools", Docs: "https://n8n.io/integrations/gitlab/", Params: []Param{
		{Key: "host", Label: "Host", Type: ParamURL, Placeholder: "https://gitlab.com"},
		{Key: "token", Label: "Access token", Type: ParamPassword, Required: true, Secret: true},
		{Key: "projectId", Label: "Project id", Type: ParamText},
	}},
	{ID: "jira-software", Name: "Jira Software", Category: "Developer Tools", Docs: "https://n8n.io/integrations/jira-software/", Params: atlassianParams("projectKey")},
	{ID: "linear", Name: "Linear", Category: "Developer Tools", Docs: "https://n8n.io/integrations/linear/", Params: []Param{
		{Key: "apiKey", Label: "API key", Type: ParamPassword, Required: true, Secret: true},
		{Key: "teamId", Label: "Team id", Type: ParamText},
	}},

	{ID: "hubspot", Name: "HubSpot", Category: "CRM & Sales", Docs: "https://n8n.io/integrations/hubspot/", Params: []Param{
		{Key: "apiKey", Label: "Private app token", Type: ParamPassword, Required: true, Secret: true},
	}},
	{ID: "pipedrive", Name: "Pipedrive", Category: "CRM & Sales", Docs: "https://n8n.io/integrations/pipedrive/", Params: []Param{
		{Key: "apiKey", Label: "API token", Type: ParamPassword, Required: true, Secret: true},
	}},
	{ID: "salesforce", Name: "Salesforce", Category: "CRM & Sales", Docs: "https://n8n.io/integrations/salesforce/", Params: []Param{
		{Key: "host", Label: "Instance URL", Type: ParamURL, Required: true, Placeholder: "https://your-org.my.salesforce.com"},
		{Key: "clientId", Label: "Consumer key", Type: ParamText, Required: true},
		{Key: "clientSecret", Label: "Consumer secret", Type: ParamPassword, Required: true, Secret: true},
	}},
	{ID: "stripe", Name: "Stripe", Category: "CRM & Sales", Docs: "https://n8n.io/integrations/stripe/", Params: []Param{
		{Key: "apiKey", Label: "Secret key", Type: ParamPassword, Required: true, Secret: true, Placeholder: "sk_…"},
	}},

	{ID: "anthropic", Name: "Anthropic", Category: "AI", Docs: "https://n8n.io/integrations/anthropic/", Params: []Param{
		{Key: "apiKey", Label: "API key", Type: ParamPassword, Required: true, Secret: true},
		{Key: "model", Label: "Model", Type: ParamText, Placeholder: "claude-3-5-sonnet-latest"},
	}},
	{ID: "openai", Name: "OpenAI", Category: "AI", Docs: "https://n8n.io/integrations/openai/", Params: []Param{
		{Key: "apiKey", Label: "API key", Type: ParamPassword, Required: true, Secret: true, Placeholder: "sk-…"},
		{Key: "model", Label: "Model", Type: ParamText, Placeholder: "gpt-4o-mini"},
	}},

	{ID: "aws-s3", Name: "AWS S3", Category: "Cloud & Storage", Docs: "https://n8n.io/integrations/aws-s3/", Params: []Param{
		{Key: "accessKeyId", Label: "Access key id", Type: ParamText, Required: true},
		{Key: "secretAccessKey", Label: "Secret access key", Type: ParamPassword, Required: true, Secret: true},
		{Key: "region", Label: "Region", Type: ParamText, Placeholder: "us-east-1"},
		{Key: "bucket", Label: "Bucket", Type: ParamText, Required: true},
	}},
	{ID: "dropbox", Name: "Dropbox", Category: "Cloud & Storage", Docs: "https://n8n.io/integrations/dropbox/", Params: []Param{
		{Key: "accessToken", Label: "Access token", Type: ParamPassword, Required: true, Secret: true},
		{Key: "folderPath", Label: "Folder path", Type: ParamText, Placeholder: "/Apps/ctxforge"},
	}},
	{ID: "google-cloud-storage", Name: "Google Cloud Storage", Category: "Cloud & Storage", Docs: "https://n8n.io/integrations/google-cloud-storage/", Params: []Param{
		{Key: "clientId", Label: "Client ID", Type: ParamText, Required: true},
		{Key: "clientSecret", Label: "Client secret", Type: ParamPassword, Required: true, Secret: true},
		{Key: "bucket", Label: "Bucket", Type: ParamText, Required: true},
	}},

	{ID: "asana", Name: "Asana", Category: "Project Management", Docs: "https://n8n.io/integrations/asana/", Params: []Param{
		{Key: "accessToken", Label: "Access token", Type: ParamPassword, Required: true, Secret: true},
		{Key: "projectId", Label: "Project id", Type: ParamText},
	}},
	{ID: "clickup", Name: "ClickUp", Category: "Project Management", Docs: "https://n8n.io/integrations/clickup/", Params: []Param{
		{Key: "apiKey", Label: "API token", Type: ParamPassword, Required: true, Secret: true, Placeholder: "pk_…"},
		{Key: "listId", Label: "List id", Type: ParamText, Required: true},
	}},
	{ID: "confluence", Name: "Confluence", Category: "Project Management", Docs: "https://n8n.io/integrations/confluence/", Params: atlassianParams("spaceKey")},
	{ID: "trello", Name: "Trello", Category: "Project Management", Docs: "https://n8n.io/integrations/trello/", Params: []Param{
		{Key: "apiKey", Label: "API key", Type: ParamText, Required: true},
		{Key: "apiToken", Label: "API token", Type: ParamPassword, Required: true, Secret: true},
		{Key: "boardId", Label: "Board id", Type: ParamText},
	}},
}

// Catalog returns the curated n8n integration list, ordered by category then
// name so the UI shows a stable, grouped list.
func Catalog() []Node {
	out := append([]Node(nil), catalog...)
	// A node may declare no parameters (e.g. Code). Emit an empty slice so the
	// JSON is `[]`, never `null`: the UI reads params as a list.
	for i := range out {
		if out[i].Params == nil {
			out[i].Params = []Param{}
		}
	}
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
