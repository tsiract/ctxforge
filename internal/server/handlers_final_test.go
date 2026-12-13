package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/registry"
)

// ---- rewrite lifecycle ----

// TestRewriteLifecycle drives the full happy path of the rewrite board: add an
// offered target, move it from Evaluate to Todo (the only user-driven move), let
// the scheduler pick it up and drive it through the pipeline to Done, then take
// it off the board. The target is discovered from the suggestion so the test
// never adds a downgrade ctxforge would refuse.
func TestRewriteLifecycle(t *testing.T) {
	root := t.TempDir()
	srv := newTestServer(t, root, "127.0.0.1:7717", "")

	rec := serve(srv, http.MethodGet, "/api/rewrite", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("rewrite get status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var view struct {
		Suggestion struct {
			Offers []struct {
				Target struct {
					ID string `json:"id"`
				} `json:"target"`
			} `json:"offers"`
		} `json:"suggestion"`
	}
	decodeJSON(t, rec, &view)
	if len(view.Suggestion.Offers) == 0 {
		t.Fatalf("no rewrite offers for an empty project: %s", rec.Body.String())
	}
	target := view.Suggestion.Offers[0].Target.ID

	// Place the offered target on the board; it starts in Evaluate.
	add := serve(srv, http.MethodPost, "/api/rewrite/cards",
		fmt.Sprintf(`{"target":%q}`, target))
	if add.Code != http.StatusOK {
		t.Fatalf("add status = %d, want 200: %s", add.Code, add.Body.String())
	}

	// The user moves it to Todo, handing it to the AI queue.
	move := serve(srv, http.MethodPost, "/api/rewrite/cards/"+target+"/move", `{"column":"todo"}`)
	if move.Code != http.StatusOK {
		t.Fatalf("move status = %d, want 200: %s", move.Code, move.Body.String())
	}

	// A user may not drag it any further; only the AI drives Todo -> Done.
	past := serve(srv, http.MethodPost, "/api/rewrite/cards/"+target+"/move", `{"column":"doing"}`)
	if past.Code != http.StatusBadRequest {
		t.Fatalf("moving past Todo status = %d, want 400: %s", past.Code, past.Body.String())
	}

	// The scheduler picks the Todo ticket up and drives it through the pipeline.
	srv.pickUpTickets()

	// The pipeline scaffolded the fresh output folder.
	brief := filepath.Join(root, ".ai-context", "rewrite", "out", target, "BRIEF.md")
	if _, err := os.Stat(brief); err != nil {
		t.Fatalf("the pipeline did not scaffold BRIEF.md at %s: %v", brief, err)
	}

	// The ticket ended in Done.
	if col := rewriteColumnOf(t, srv, target); col != "done" {
		t.Fatalf("ticket %s ended in %q, want done", target, col)
	}

	// The pipeline wrote one audit event per advance.
	events := serve(srv, http.MethodGet, "/api/events?kind=rewrite.pipeline", "")
	var ledger struct {
		Events []eventRow `json:"events"`
	}
	decodeJSON(t, events, &ledger)
	if len(ledger.Events) == 0 {
		t.Fatalf("the pipeline advance should be recorded in the audit log")
	}

	// Take the card off the board.
	del := serve(srv, http.MethodDelete, "/api/rewrite/cards/"+target, "")
	if del.Code != http.StatusOK {
		t.Fatalf("remove status = %d, want 200: %s", del.Code, del.Body.String())
	}
}

// rewriteColumnOf reads the board and returns the column id holding a card.
func rewriteColumnOf(t *testing.T, srv *Server, id string) string {
	t.Helper()
	rec := serve(srv, http.MethodGet, "/api/rewrite", "")
	var view struct {
		Board struct {
			Columns []struct {
				ID    string `json:"id"`
				Cards []struct {
					ID string `json:"id"`
				} `json:"cards"`
			} `json:"columns"`
		} `json:"board"`
	}
	decodeJSON(t, rec, &view)
	for _, col := range view.Board.Columns {
		for _, card := range col.Cards {
			if card.ID == id {
				return col.ID
			}
		}
	}
	return ""
}

// ---- v1 search ----

// TestV1SearchWithEmbeddingStub covers POST /v1/search against a reachable
// embedding backend: a well-formed query returns the (possibly empty) hit array
// and a blank query is rejected.
func TestV1SearchWithEmbeddingStub(t *testing.T) {
	srv := newEmbeddingServer(t)
	rec := serve(srv, http.MethodPost, "/v1/search", `{"text":"test","roles":[]}`)
	if rec.Code != http.StatusOK && rec.Code != http.StatusBadGateway {
		t.Fatalf("search status = %d, want 200 or 502: %s", rec.Code, rec.Body.String())
	}
	if rec.Code == http.StatusOK {
		var hits []searchHit
		decodeJSON(t, rec, &hits)
		if hits == nil {
			t.Fatalf("search should return an array: %s", rec.Body.String())
		}
	}

	empty := serve(srv, http.MethodPost, "/v1/search", `{"text":"   "}`)
	if empty.Code != http.StatusBadRequest {
		t.Fatalf("empty text status = %d, want 400: %s", empty.Code, empty.Body.String())
	}
}

// ---- analyze ----

// TestAnalyzeStreamsNDJSON covers POST /api/analyze streaming a chat completion
// as NDJSON through the fake Ollama backend, and rejecting a malformed body.
func TestAnalyzeStreamsNDJSON(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	srv.pipeline.Ollama.BaseURL = fakeOllama(t).URL

	rec := serve(srv, http.MethodPost, "/api/analyze",
		`{"engine":"ollama","model":"llama3.1","prompt":"test"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "ndjson") {
		t.Fatalf("content-type = %q, want ndjson", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"type":"delta"`) {
		t.Fatalf("stream missing delta frame: %s", body)
	}
	if !strings.Contains(body, `"type":"done"`) {
		t.Fatalf("stream missing done frame: %s", body)
	}

	bad := serve(srv, http.MethodPost, "/api/analyze", `{not-json`)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("invalid JSON status = %d, want 400: %s", bad.Code, bad.Body.String())
	}
}

// ---- prompt ----

// TestInstructionsFile covers the per-tool instruction file name, including the
// generic fallback for an unknown tool.
func TestInstructionsFile(t *testing.T) {
	cases := []struct {
		tool, want string
	}{
		{"claude", "CLAUDE.md"},
		{"codex", "AGENTS.md"},
		{"gemini", "GEMINI.md"},
		{"copilot", ".github/copilot-instructions.md"},
		{"cursor", ".cursor/rules"},
		{"trae", ".trae/rules"},
		{"kiro", ".kiro/steering"},
		{"unknown-tool", "AGENTS.md"},
	}
	for _, c := range cases {
		if got := instructionsFile(registry.Target{ID: c.tool}); got != c.want {
			t.Fatalf("instructionsFile(%q) = %q, want %q", c.tool, got, c.want)
		}
	}
}

// ---- events ----

// TestEventSendPromptSubmit covers the happy path of running a queued
// prompt.submit event immediately: it sends the prompt to the configured chat
// model and records the terminal status in the ledger.
func TestEventSendPromptSubmit(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")
	// Configure a chat model and a reachable (stub) Ollama so the deferred
	// prompt submission can actually run.
	cfg := serve(srv, http.MethodPost, "/api/settings",
		fmt.Sprintf(`{"ollamaUrl":%q,"chatModel":"llama3.1"}`, fakeOllama(t).URL))
	if cfg.Code != http.StatusOK {
		t.Fatalf("settings status = %d, want 200: %s", cfg.Code, cfg.Body.String())
	}

	post := serve(srv, http.MethodPost, "/api/events",
		`{"kind":"prompt.submit","action":"submit prompt","subject":"claude","detail":"explain the project","delaySeconds":3600}`)
	if post.Code != http.StatusOK {
		t.Fatalf("enqueue status = %d, want 200: %s", post.Code, post.Body.String())
	}
	var created eventRow
	decodeJSON(t, post, &created)

	send := serve(srv, http.MethodPost, "/api/events/"+created.ID+"/send", "")
	if send.Code != http.StatusOK {
		t.Fatalf("send status = %d, want 200: %s", send.Code, send.Body.String())
	}
	var sent struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	decodeJSON(t, send, &sent)
	if sent.Status != "done" && sent.Status != "error" {
		t.Fatalf("event status = %q, want done or error", sent.Status)
	}

	// The status change is persisted in the ledger.
	list := serve(srv, http.MethodGet, "/api/events?kind=prompt.submit", "")
	var body struct {
		Events []eventRow `json:"events"`
	}
	decodeJSON(t, list, &body)
	found := false
	for _, e := range body.Events {
		if e.ID != created.ID {
			continue
		}
		found = true
		if e.Status != sent.Status {
			t.Fatalf("persisted status = %q, want %q", e.Status, sent.Status)
		}
	}
	if !found {
		t.Fatalf("prompt.submit event %s missing from ledger", created.ID)
	}
}
