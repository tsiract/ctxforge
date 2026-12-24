package server

import (
	"net/http"
	"testing"
)

// TestAIWaysSeed covers the synthetic default: before the user configures
// anything, one agent way exists for the project's tool, so the pages have a
// usable way and the rewrite scheduler runs on that tool.
func TestAIWaysSeed(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	want := srv.resolveSkillTool("").ID
	if got := srv.rewriteWayTool(); got != want {
		t.Fatalf("rewriteWayTool() = %q, want seeded %q", got, want)
	}
	ways := srv.aiWays()
	if len(ways.Ways) != 1 || ways.Ways[0].Kind != wayKindAgent || ways.Ways[0].Tool != want {
		t.Fatalf("seeded ways = %+v, want one agent way for %q", ways.Ways, want)
	}
	if ways.Default != ways.Ways[0].ID {
		t.Fatalf("default = %q, want the seeded way %q", ways.Default, ways.Ways[0].ID)
	}
}

// TestAIWaysSaveAndMap covers the central model: saving ways with a mapping
// resolves each action through the mapping, and the rewrite action runs on the
// mapped agent even when the default way is a Local LLM.
func TestAIWaysSaveAndMap(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/settings", `{
		"aiWays":[
			{"id":"local","name":"Local","kind":"llm","url":"http://localhost:11434","chatModel":"llama3.1","embeddingModel":"nomic-embed-text"},
			{"id":"codex","name":"Codex","kind":"agent","tool":"codex"}
		],
		"defaultWay":"local",
		"aiMapping":{"rewrite":"codex","analyze":"local"}
	}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := srv.rewriteWayTool(); got != "codex" {
		t.Fatalf("rewriteWayTool() = %q, want codex", got)
	}
	if w, ok := srv.wayFor("analyze"); !ok || w.ID != "local" || w.Kind != wayKindLLM {
		t.Fatalf("wayFor(analyze) = %+v (ok=%v), want the local LLM way", w, ok)
	}
	// An action with no mapping falls back to the default way.
	if w, ok := srv.wayFor("prompt"); !ok || w.ID != "local" {
		t.Fatalf("wayFor(prompt) = %+v (ok=%v), want the default way", w, ok)
	}
}

// TestRewriteWayToolIgnoresLLM covers the honesty rule: a rewrite needs an
// agent, so a Local LLM way (even the default or the mapping) is never reported
// as the rewrite tool — the server falls back to its own default.
func TestRewriteWayToolIgnoresLLM(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	serve(srv, http.MethodPost, "/api/settings", `{
		"aiWays":[{"id":"local","name":"Local","kind":"llm","url":"http://localhost:11434","chatModel":"m"}],
		"defaultWay":"local",
		"aiMapping":{"rewrite":"local"}
	}`)
	if got := srv.rewriteWayTool(); got == "local" {
		t.Fatalf("rewriteWayTool() = %q, want a real agent, not the LLM way", got)
	}
}

// TestSettingsPostOmittingAIWaysKeepsStored covers the partial-write guard: a
// later POST that omits aiWays keeps the stored set instead of wiping it.
func TestSettingsPostOmittingAIWaysKeepsStored(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	rec := serve(srv, http.MethodPost, "/api/settings",
		`{"aiWays":[{"id":"codex","name":"Codex","kind":"agent","tool":"codex"}],"defaultWay":"codex"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	// A partial write (only a model) must not wipe the stored ways.
	rec = serve(srv, http.MethodPost, "/api/settings", `{"chatModel":"llama3.1"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		AIWays     []aiWay           `json:"aiWays"`
		DefaultWay string            `json:"defaultWay"`
		AIMapping  map[string]string `json:"aiMapping"`
	}
	decodeJSON(t, rec, &body)
	if len(body.AIWays) != 1 || body.AIWays[0].ID != "codex" {
		t.Fatalf("aiWays = %+v, want the stored codex way kept", body.AIWays)
	}
	if body.DefaultWay != "codex" {
		t.Fatalf("defaultWay = %q, want codex kept", body.DefaultWay)
	}
	if got := srv.rewriteWayTool(); got != "codex" {
		t.Fatalf("rewriteWayTool() = %q, want codex after a partial write", got)
	}
}
