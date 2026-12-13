package similar

import (
	"strconv"
	"strings"
)

// conceptGroups maps clusters of words that developers use interchangeably onto
// one concept. Each group is a list of single-word aliases (lowercase). The
// position in the slice is the concept id, so the groups must stay stable.
//
// This is the whole of the "semantic" layer: a curated synonym lexicon built
// into the binary. It needs no model, no download and no network. It gives
// recall across wording (a query for "auth" can match a file about "login"), but
// it is a thesaurus, not embeddings, and it does not understand meaning.
var conceptGroups = [][]string{
	{"auth", "authenticate", "authentication", "login", "signin", "logout", "signup", "register", "credential", "credentials", "password", "passwd", "oauth", "sso", "mfa", "otp", "jwt", "token", "session", "cookie", "bearer"},
	{"authorize", "authorization", "permission", "permissions", "role", "roles", "rbac", "acl", "policy", "policies", "grant", "scope", "scopes", "privilege"},
	{"user", "users", "account", "accounts", "profile", "profiles", "member", "members", "customer", "customers", "identity"},
	{"payment", "payments", "pay", "billing", "invoice", "invoices", "charge", "charges", "refund", "refunds", "subscription", "subscriptions", "checkout", "price", "pricing", "currency", "stripe"},
	{"order", "orders", "cart", "basket", "purchase", "purchases", "shipping", "delivery", "fulfillment"},
	{"notification", "notifications", "notify", "email", "emails", "mail", "smtp", "push", "sms", "alert", "alerts", "reminder", "reminders"},
	{"search", "query", "queries", "filter", "filters", "index", "indexing", "elasticsearch", "lookup"},
	{"analytics", "report", "reports", "reporting", "metric", "metrics", "statistics", "stats", "dashboard", "dashboards", "insight", "insights", "chart", "charts"},
	{"config", "configuration", "settings", "setting", "option", "options", "preference", "preferences", "env", "environment", "envvar", "flag", "flags", "toggle"},
	{"log", "logs", "logging", "logger", "trace", "tracing", "telemetry", "observability", "audit", "monitoring", "monitor"},
	{"database", "db", "sql", "postgres", "postgresql", "mysql", "sqlite", "mongodb", "mongo", "redis", "schema", "migration", "migrations", "table", "tables", "orm", "persist", "persistence", "dao"},
	{"api", "endpoint", "endpoints", "route", "routes", "router", "routing", "handler", "handlers", "controller", "controllers", "rest", "restful", "graphql", "grpc", "request", "response", "http", "webhook", "webhooks"},
	{"cache", "caching", "memcache", "memcached", "invalidation", "ttl"},
	{"queue", "queues", "job", "jobs", "worker", "workers", "task", "tasks", "scheduler", "cron", "background", "async", "broker", "kafka", "rabbitmq", "message", "messages"},
	{"test", "tests", "testing", "spec", "specs", "mock", "mocks", "stub", "stubs", "fixture", "fixtures", "assert", "assertion", "coverage", "unittest"},
	{"deploy", "deployment", "deployments", "release", "releases", "ci", "cd", "pipeline", "pipelines", "docker", "kubernetes", "k8s", "helm", "terraform", "ansible"},
	{"security", "secure", "encrypt", "encryption", "decrypt", "crypto", "cryptography", "hash", "hashing", "salt", "secret", "secrets", "key", "keys", "cert", "certificate", "tls", "ssl", "vault", "sanitize", "csrf", "xss"},
	{"storage", "file", "files", "upload", "uploads", "download", "downloads", "attachment", "attachments", "blob", "bucket", "s3", "asset", "assets", "image", "images", "media"},
	{"validate", "validation", "validator", "verify", "verification", "constraint", "constraints", "sanitization", "input"},
	{"error", "errors", "err", "exception", "exceptions", "failure", "failures", "fault", "retry", "retries", "fallback", "panic"},
	{"pagination", "paginate", "cursor", "offset", "limit", "sort", "sorting"},
	{"locale", "locales", "i18n", "l10n", "translation", "translations", "translate", "language", "languages", "internationalization"},
	{"date", "dates", "time", "timestamp", "datetime", "duration", "timezone", "calendar", "schedule"},
	{"state", "store", "reducer", "action", "actions", "dispatch", "selector", "observable", "reactive", "reactivity"},
	{"ui", "component", "components", "view", "views", "page", "pages", "widget", "widgets", "layout", "style", "styles", "theme", "themes", "render", "renderer"},
}

// conceptOf maps an alias to its concept id. Built once from conceptGroups.
var conceptOf = buildConceptIndex()

func buildConceptIndex() map[string]int {
	m := make(map[string]int)
	for id, group := range conceptGroups {
		for _, alias := range group {
			m[alias] = id
		}
	}
	return m
}

// conceptToken is the synthetic token for a concept. It contains a slash, which
// tokenize never emits, so it can never collide with a real word.
func conceptToken(id int) string { return "concept/" + strconv.Itoa(id) }

// conceptTokens returns the concept token for a word, if the lexicon knows it.
// A trailing plural "s" is folded so "tokens" reaches the "token" concept.
func conceptTokens(word string) []string {
	if id, ok := conceptOf[word]; ok {
		return []string{conceptToken(id)}
	}
	if len(word) > 3 && strings.HasSuffix(word, "s") {
		if id, ok := conceptOf[word[:len(word)-1]]; ok {
			return []string{conceptToken(id)}
		}
	}
	return nil
}
