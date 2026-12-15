package server

import (
	"encoding/json"
	"strings"

	"github.com/tsiract/ctxforge/internal/registry"
)

// An AI way is one named way of doing AI work, configured once in Settings.
// ctxforge offers two kinds: a Local LLM (any server that speaks the Ollama
// HTTP API) and an agent / IDE-CLI (a documented registry target). Actions map
// to a way, so a page never re-asks which AI to use — it shows the way it will
// run with and changes it in Settings.
const (
	wayKindLLM   = "llm"
	wayKindAgent = "agent"
)

// aiWayActions is the closed set of actions a way can be mapped to. Knowledge
// takes no AI way (it uses the embedding model), and Questions and Skills are
// human and file work, so they are deliberately absent.
var aiWayActions = []string{"analyze", "prompt", "rewrite"}

// aiWayEfforts is the closed set of reasoning efforts ctxforge offers. Only
// these three are documented by both Claude Code and Codex, so a configured
// effort is always accepted by a tool.
var aiWayEfforts = []string{"low", "medium", "high"}

// aiActionSetting is the per-action configuration shown beside each action
// under "Map actions to ways": the reasoning effort an agent runs with and,
// for the analyze run only, whether it augments its prompt with the local
// knowledge base (RAG) and the scope it retrieves with.
type aiActionSetting struct {
	Effort string   `json:"effort,omitempty"`
	RAG    bool     `json:"rag,omitempty"`
	Query  string   `json:"query,omitempty"`
	Roles  []string `json:"roles,omitempty"`
}

// aiWay is one named AI way. A Local LLM carries a URL and its models; an agent
// carries a registry target id. The unused half is cleared on save, so a way can
// never claim both.
type aiWay struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Kind           string `json:"kind"`
	URL            string `json:"url,omitempty"`
	ChatModel      string `json:"chatModel,omitempty"`
	EmbeddingModel string `json:"embeddingModel,omitempty"`
	Tool           string `json:"tool,omitempty"`
}

// aiWayStore is the persisted shape, stored as one JSON value under the `aiWays`
// kv key so the flat table needs no schema change.
type aiWayStore struct {
	Ways    []aiWay                    `json:"ways"`
	Default string                     `json:"default"`
	Mapping map[string]string          `json:"mapping"`
	Actions map[string]aiActionSetting `json:"actions,omitempty"`
}

// aiWays reads the stored ways. When none have been configured it returns the
// seeded default (seedStore), so a fresh install has a working way without
// asking the user anything.
func (s *Server) aiWays() aiWayStore {
	raw := s.setting("aiWays", "")
	if raw == "" {
		return s.seedStore()
	}
	var stored aiWayStore
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return s.seedStore()
	}
	ways := normalizeWays(stored.Ways)
	return aiWayStore{
		Ways:    ways,
		Default: normalizeDefault(stored.Default, ways),
		Mapping: normalizeMapping(stored.Mapping, ways),
		Actions: normalizeActions(stored.Actions),
	}
}

// seedStore is the synthetic state before the user saves anything: one agent
// way for the tool the project already uses, which mirrors the long-standing
// default of running the analysis on the IDE/CLI the skill is installed for.
func (s *Server) seedStore() aiWayStore {
	ways := s.seedWays()
	return aiWayStore{Ways: ways, Default: ways[0].ID, Mapping: map[string]string{}, Actions: map[string]aiActionSetting{}}
}

// seedWays is the synthetic default: one agent way for the project's tool, so
// the pages have a usable way before the user configures anything.
func (s *Server) seedWays() []aiWay {
	t := s.resolveSkillTool("")
	return []aiWay{{ID: t.ID, Name: t.DisplayName, Kind: wayKindAgent, Tool: t.ID}}
}

// saveAIWays normalizes and persists the ways, the default, the mapping and the
// per-action settings.
func (s *Server) saveAIWays(ways []aiWay, defaultID string, mapping map[string]string, actions map[string]aiActionSetting) error {
	normalized := normalizeWays(ways)
	store := aiWayStore{
		Ways:    normalized,
		Default: normalizeDefault(defaultID, normalized),
		Mapping: normalizeMapping(mapping, normalized),
		Actions: normalizeActions(actions),
	}
	raw, err := json.Marshal(store)
	if err != nil {
		return err
	}
	return s.store.SetKV("aiWays", string(raw))
}

// actionSetting resolves the configuration for one action, falling back to the
// safe defaults when the action has not been configured, so a caller never
// needs its own default.
func (s *Server) actionSetting(action string) aiActionSetting {
	return normalizeActionSetting(action, s.aiWays().Actions[action])
}

// wayFor resolves the way an action runs with: its mapping, else the default.
// ok is false when no way matches, so a caller keeps its own fallback.
func (s *Server) wayFor(action string) (aiWay, bool) {
	store := s.aiWays()
	if id := store.Mapping[action]; id != "" {
		if w, ok := findWay(store.Ways, id); ok {
			return w, true
		}
	}
	if w, ok := findWay(store.Ways, store.Default); ok {
		return w, true
	}
	return aiWay{}, false
}

// wayTool returns the registry tool id a way runs with, when it is an agent.
func (w aiWay) wayTool() (string, bool) {
	if w.Kind != wayKindAgent || strings.TrimSpace(w.Tool) == "" {
		return "", false
	}
	if _, ok := registry.Find(w.Tool); !ok {
		return "", false
	}
	return w.Tool, true
}

func findWay(ways []aiWay, id string) (aiWay, bool) {
	if id == "" {
		return aiWay{}, false
	}
	for _, w := range ways {
		if w.ID == id {
			return w, true
		}
	}
	return aiWay{}, false
}

// normalizeWays drops nameless or duplicate ways, clamps the kind and clears
// the fields the kind does not use.
func normalizeWays(in []aiWay) []aiWay {
	out := make([]aiWay, 0, len(in))
	seen := map[string]bool{}
	for _, w := range in {
		w.Name = strings.TrimSpace(w.Name)
		w.Kind = strings.TrimSpace(w.Kind)
		if w.Kind != wayKindLLM {
			w.Kind = wayKindAgent
		}
		w.URL = strings.TrimRight(strings.TrimSpace(w.URL), "/")
		w.ChatModel = strings.TrimSpace(w.ChatModel)
		w.EmbeddingModel = strings.TrimSpace(w.EmbeddingModel)
		w.Tool = strings.TrimSpace(w.Tool)
		if w.Kind == wayKindLLM {
			w.Tool = ""
		} else {
			w.URL, w.ChatModel, w.EmbeddingModel = "", "", ""
		}
		id := sanitizeID(w.ID)
		if id == "" {
			id = sanitizeID(w.Name)
		}
		if id == "" || seen[id] {
			continue
		}
		w.ID = id
		seen[id] = true
		if w.Name == "" {
			w.Name = id
		}
		out = append(out, w)
	}
	return out
}

// normalizeDefault keeps the default only when it names a way that exists.
func normalizeDefault(id string, ways []aiWay) string {
	if _, ok := findWay(ways, sanitizeID(id)); ok {
		return sanitizeID(id)
	}
	return ""
}

// normalizeMapping keeps only known actions that point at an existing way.
func normalizeMapping(m map[string]string, ways []aiWay) map[string]string {
	out := map[string]string{}
	for _, action := range aiWayActions {
		if id := sanitizeID(m[action]); id != "" {
			if _, ok := findWay(ways, id); ok {
				out[action] = id
			}
		}
	}
	return out
}

// normalizeActions keeps only known actions and clamps each one's fields.
func normalizeActions(in map[string]aiActionSetting) map[string]aiActionSetting {
	out := map[string]aiActionSetting{}
	for _, action := range aiWayActions {
		as, ok := in[action]
		if !ok {
			continue
		}
		out[action] = normalizeActionSetting(action, as)
	}
	return out
}

// normalizeActionSetting clamps one action's setting: the effort to the offered
// set and, for any action that never augments a prompt, the RAG fields cleared.
func normalizeActionSetting(action string, as aiActionSetting) aiActionSetting {
	as.Effort = normalizeEffort(as.Effort)
	as.Query = strings.TrimSpace(as.Query)
	as.Roles = cleanRoles(as.Roles)
	if action != "analyze" {
		as.RAG, as.Query, as.Roles = false, "", nil
	}
	return as
}

// normalizeEffort keeps only the offered efforts, falling back to the safe
// default so a configured value can never be rejected by a tool.
func normalizeEffort(v string) string {
	v = strings.TrimSpace(v)
	for _, e := range aiWayEfforts {
		if v == e {
			return v
		}
	}
	return "medium"
}

// cleanRoles trims a role list and drops blanks, returning nil when empty so the
// JSON stays small.
func cleanRoles(in []string) []string {
	out := make([]string, 0, len(in))
	for _, r := range in {
		if t := strings.TrimSpace(r); t != "" {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
