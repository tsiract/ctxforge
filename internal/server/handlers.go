package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/tsiract/ctxforge/internal/rag"
	"github.com/tsiract/ctxforge/internal/store"
)

// ---- integrations ----

type integrationView struct {
	BaseURL    string `json:"baseUrl"`
	Email      string `json:"email"`
	Token      string `json:"token"`
	HasToken   bool   `json:"hasToken"`
	ScopeID    string `json:"scopeId"`
	ScopeRoles string `json:"scopeRoles"`
}

type integrationsView struct {
	Jira       integrationView `json:"jira"`
	Confluence integrationView `json:"confluence"`
}

func view(it store.Integration) integrationView {
	return integrationView{
		BaseURL:    it.BaseURL,
		Email:      it.Email,
		HasToken:   it.Token != "",
		ScopeID:    it.Scope.ID,
		ScopeRoles: strings.Join(it.Scope.Roles, ","),
	}
}

func (s *Server) handleIntegrationsGet(w http.ResponseWriter, r *http.Request) {
	jira, _ := s.store.GetIntegration("jira")
	conf, _ := s.store.GetIntegration("confluence")
	writeJSON(w, http.StatusOK, integrationsView{Jira: view(jira), Confluence: view(conf)})
}

type integrationsPayload struct {
	Jira       integrationView `json:"jira"`
	Confluence integrationView `json:"confluence"`
}

func (s *Server) handleIntegrationsPost(w http.ResponseWriter, r *http.Request) {
	var body integrationsPayload
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid integrations payload"))
		return
	}
	saved := []struct {
		id string
		v  integrationView
	}{{"jira", body.Jira}, {"confluence", body.Confluence}}
	for _, pair := range saved {
		it := store.Integration{
			BaseURL: strings.TrimSpace(pair.v.BaseURL),
			Email:   strings.TrimSpace(pair.v.Email),
			Token:   pair.v.Token,
			Scope:   store.Scope{ID: strings.TrimSpace(pair.v.ScopeID), Roles: splitList(pair.v.ScopeRoles)},
		}
		if err := s.store.SaveIntegration(pair.id, it); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	s.record("integration.save", "save integrations", "done", "jira,confluence", "")
	s.handleIntegrationsGet(w, r)
}

type importRequest struct {
	Key   string      `json:"key"`
	ID    string      `json:"id"`
	Scope store.Scope `json:"scope"`
}

func (s *Server) handleJiraVerify(w http.ResponseWriter, r *http.Request) {
	it, _ := s.store.GetIntegration("jira")
	conn := rag.JiraConnector{BaseURL: it.BaseURL, Email: it.Email, APIToken: it.Token}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := conn.Verify(ctx); err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	s.record("integration.verify", "verify Jira", "done", it.BaseURL, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleJiraImport(w http.ResponseWriter, r *http.Request) {
	var body importRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil || strings.TrimSpace(body.Key) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("missing Jira issue key"))
		return
	}
	it, _ := s.store.GetIntegration("jira")
	conn := rag.JiraConnector{BaseURL: it.BaseURL, Email: it.Email, APIToken: it.Token}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	doc, err := conn.FetchIssue(ctx, strings.TrimSpace(body.Key))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	doc.Scope = rag.Scope{ID: body.Scope.ID, Roles: body.Scope.Roles}
	info, err := s.process(ctx, doc)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	s.record("integration.import", "import Jira issue", "done", strings.TrimSpace(body.Key), "")
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleConfluenceVerify(w http.ResponseWriter, r *http.Request) {
	it, _ := s.store.GetIntegration("confluence")
	conn := rag.ConfluenceConnector{BaseURL: it.BaseURL, Email: it.Email, APIToken: it.Token}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := conn.Verify(ctx); err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	s.record("integration.verify", "verify Confluence", "done", it.BaseURL, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleConfluenceImport(w http.ResponseWriter, r *http.Request) {
	var body importRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil || strings.TrimSpace(body.ID) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("missing Confluence page id"))
		return
	}
	it, _ := s.store.GetIntegration("confluence")
	conn := rag.ConfluenceConnector{BaseURL: it.BaseURL, Email: it.Email, APIToken: it.Token}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	doc, err := conn.FetchPage(ctx, strings.TrimSpace(body.ID))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	doc.Scope = rag.Scope{ID: body.Scope.ID, Roles: body.Scope.Roles}
	info, err := s.process(ctx, doc)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	s.record("integration.import", "import Confluence page", "done", strings.TrimSpace(body.ID), "")
	writeJSON(w, http.StatusOK, info)
}

// ---- progress ----

// reconstructionDocs is the catalog of expected reconstruction outputs, mirroring
// the ctxforge-analyze skill reference 09-document-catalog.md.
var reconstructionDocs = []string{
	"index.md",
	"product-overview.md",
	"functional-capabilities.md",
	"domain-model.md",
	"business-workflows.md",
	"business-rules.md",
	"state-machines.md",
	"data-contracts.md",
	"api-contracts.md",
	"integration-contracts.md",
	"authorization-model.md",
	"security-requirements.md",
	"cicd-and-release.md",
	"deployment-architecture.md",
	"operational-requirements.md",
	"failure-behavior.md",
	"non-functional-requirements.md",
	"acceptance-criteria.md",
	"target-architecture.md",
	"known-deviations.md",
	"external-services.md",
	"rebuild-guide.md",
}

type progressDoc struct {
	Name   string `json:"name"`
	Status string `json:"status"` // present | missing
	Why    string `json:"why,omitempty"`
	Bytes  int64  `json:"bytes,omitempty"`
}

// handleProgress compares the expected catalog against
// .ai-context/reconstruction/ so the UI can show documented work and gaps.
func (s *Server) handleProgress(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Join(s.root, ".ai-context", "reconstruction")
	found := map[string]int64{}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if info, err := e.Info(); err == nil {
				found[e.Name()] = info.Size()
			}
		}
	} else if !os.IsNotExist(err) {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	docs := make([]progressDoc, 0, len(reconstructionDocs))
	present := 0
	for _, name := range reconstructionDocs {
		if size, ok := found[name]; ok && size > 0 {
			docs = append(docs, progressDoc{Name: name, Status: "present", Bytes: size})
			present++
			continue
		}
		why := "not generated yet"
		if _, ok := found[name]; ok {
			why = "file is empty"
		}
		docs = append(docs, progressDoc{Name: name, Status: "missing", Why: why})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"outputDir": filepath.ToSlash(dir),
		"documents": docs,
		"present":   present,
		"total":     len(docs),
	})
}

// ---- models ----

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	names, err := s.pipeline.Ollama.Tags(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"embedding": []string{},
			"chat":      []string{},
			"vision":    []string{},
			"warning":   "Cannot reach Ollama: " + err.Error(),
		})
		return
	}
	embedding, chat, vision := []string{}, []string{}, []string{}
	for _, n := range names {
		ln := strings.ToLower(n)
		switch {
		case strings.Contains(ln, "embed"):
			embedding = append(embedding, n)
		case isVisionModel(ln):
			vision = append(vision, n)
		default:
			chat = append(chat, n)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"embedding": embedding, "chat": chat, "vision": vision})
}

func isVisionModel(lower string) bool {
	for _, marker := range []string{"llava", "vision", "bakllava", "moondream", "minicpm-v", "qwen2-vl", "gemma3"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// ---- models (managed AI model catalogue, an admin CRUD table) ----

// modelDefaultKeys maps each accepted kind to the setting key that its default
// model backs, so the embedding/chat/OCR pipeline keeps reading one place.
var modelDefaultKeys = map[string]string{
	"embedding": "embeddingModel",
	"chat":      "chatModel",
	"vision":    "ocrModel",
}

// modelView is one row of the models table.
type modelView struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	IsDefault bool   `json:"is_default"`
	CreatedAt string `json:"created_at"`
}

func (s *Server) handleModelsList(w http.ResponseWriter, r *http.Request) {
	models, err := s.store.ListModels()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]modelView, 0, len(models))
	for _, m := range models {
		out = append(out, modelView{ID: m.ID, Kind: m.Kind, Name: m.Name, IsDefault: m.IsDefault, CreatedAt: m.CreatedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": out})
}

type modelPayload struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	IsDefault bool   `json:"is_default"`
}

// handleModelSave creates or updates a model row. A missing id is derived from
// the kind and name so the UI can POST the same shape for create and edit.
func (s *Server) handleModelSave(w http.ResponseWriter, r *http.Request) {
	var body modelPayload
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid model"))
		return
	}
	body.Kind = strings.ToLower(strings.TrimSpace(body.Kind))
	body.Name = strings.TrimSpace(body.Name)
	if _, ok := modelDefaultKeys[body.Kind]; !ok {
		writeErr(w, http.StatusBadRequest, errors.New("kind must be embedding, chat or vision"))
		return
	}
	if body.Name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("model name is required"))
		return
	}
	id := sanitizeID(body.ID)
	if id == "" {
		id = sanitizeID(body.Kind + "-" + body.Name)
	}
	if err := s.store.SaveModel(store.Model{ID: id, Kind: body.Kind, Name: body.Name, IsDefault: body.IsDefault}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.syncModelDefaults()
	s.record("models.save", "save model", "done", body.Kind+":"+body.Name, "")
	s.handleModelsList(w, r)
}

func (s *Server) handleModelDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	m, err := s.store.GetModel(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("model not found"))
		return
	}
	if err := s.store.DeleteModel(id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.syncModelDefaults()
	s.record("models.delete", "delete model", "done", m.Kind+":"+m.Name, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleModelDefault(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.SetModelDefault(id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.syncModelDefaults()
	s.record("models.default", "set default model", "done", id, "")
	s.handleModelsList(w, r)
}

// syncModelDefaults copies each kind's default model name onto its setting key,
// so the pipeline keeps reading the scalar settings as before.
func (s *Server) syncModelDefaults() {
	for kind, key := range modelDefaultKeys {
		name := ""
		if m, ok, err := s.store.DefaultModel(kind); err == nil && ok {
			name = m.Name
		}
		_ = s.store.SetKV(key, name)
	}
}

// seedModels seeds the catalogue from the effective settings once, the first run
// after this feature existed, so the admin table reflects the current setup.
func (s *Server) seedModels() {
	if v, _ := s.store.GetKV("modelsSeeded", ""); v == "1" {
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	seed := map[string]string{
		"embedding": s.embeddingModel(),
		"chat":      s.setting("chatModel", ""),
		"vision":    s.ocrModel(),
	}
	for kind, name := range seed {
		if name == "" {
			continue
		}
		_ = s.store.SaveModel(store.Model{
			ID:        sanitizeID(kind + "-" + name),
			Kind:      kind,
			Name:      name,
			IsDefault: true,
			CreatedAt: now,
		})
	}
	_ = s.store.SetKV("modelsSeeded", "1")
}

// ---- analyze ----

type analyzeRequest struct {
	Engine         string   `json:"engine"`
	Model          string   `json:"model"`
	EmbeddingModel string   `json:"embeddingModel"`
	Effort         string   `json:"effort"`
	Prompt         string   `json:"prompt"`
	UseRAG         bool     `json:"useRag"`
	Query          string   `json:"query"`
	Roles          []string `json:"roles"`
}

func (s *Server) handleAnalyze(w http.ResponseWriter, r *http.Request) {
	var body analyzeRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid analyze request"))
		return
	}

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, _ := w.(http.Flusher)
	enc := json.NewEncoder(w)
	emit := func(kind, data string) {
		_ = enc.Encode(map[string]string{"type": kind, "data": data})
		if flusher != nil {
			flusher.Flush()
		}
	}

	// One analysis at a time keeps a local model from thrashing.
	s.analyzeMu.Lock()
	defer s.analyzeMu.Unlock()

	ctx := r.Context()
	prompt := strings.TrimSpace(body.Prompt)
	if prompt == "" {
		prompt = "Analyze this project and report its purpose, capabilities and risks."
	}

	if body.UseRAG {
		if err := s.augmentWithKnowledge(ctx, &prompt, body, emit); err != nil {
			emit("log", "RAG skipped: "+err.Error())
		}
	}

	if body.Engine == "agent" {
		s.record("analyze", "analyze with agent", "done", body.Model, "rag="+boolLabel(body.UseRAG))
		s.runAgent(ctx, body.Model, prompt, emit)
		return
	}

	model := strings.TrimSpace(body.Model)
	if model == "" {
		model = s.setting("chatModel", "")
	}
	if model == "" {
		emit("error", "no chat model selected")
		emit("done", "")
		return
	}
	emit("log", "Generating with "+model+"…")
	err := s.pipeline.Ollama.GenerateStream(ctx, model, prompt, func(delta string) error {
		emit("delta", delta)
		return nil
	})
	if err != nil {
		emit("error", err.Error())
	}
	s.record("analyze", "analyze with model", "done", model, "rag="+boolLabel(body.UseRAG))
	emit("done", "")
}

func boolLabel(v bool) string {
	if v {
		return "on"
	}
	return "off"
}

// augmentWithKnowledge prepends the top retrieval hits to the prompt.
func (s *Server) augmentWithKnowledge(ctx context.Context, prompt *string, body analyzeRequest, emit func(string, string)) error {
	query := strings.TrimSpace(body.Query)
	if query == "" {
		query = *prompt
	}
	if query == "" {
		return nil
	}
	model := body.EmbeddingModel
	if model == "" {
		model = s.embeddingModel()
	}
	embedCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	vec, err := s.pipeline.Ollama.Embed(embedCtx, model, truncate(query, 4000))
	if err != nil {
		return err
	}
	hits, err := s.store.Search(vec, body.Roles, 5)
	if err != nil {
		return err
	}
	if len(hits) == 0 {
		emit("log", "No knowledge base matches for the retrieval query")
		return nil
	}
	var b strings.Builder
	b.WriteString("Relevant context retrieved from the local knowledge base:\n\n")
	for _, h := range hits {
		fmt.Fprintf(&b, "--- %s (score %.2f) ---\n%s\n\n", h.DocumentID, h.Score, h.Content)
	}
	*prompt = b.String() + "\n" + *prompt
	emit("log", fmt.Sprintf("Added %d knowledge chunks to the prompt", len(hits)))
	return nil
}

// runAgent streams the output of a local agent CLI given a prompt argument.
func (s *Server) runAgent(ctx context.Context, exe, prompt string, emit func(string, string)) {
	exe = strings.TrimSpace(exe)
	if exe == "" {
		emit("error", "no agent executable selected")
		emit("done", "")
		return
	}
	path, err := exec.LookPath(exe)
	if err != nil {
		emit("error", fmt.Sprintf("agent %q not found on PATH", exe))
		emit("done", "")
		return
	}
	cmd := exec.CommandContext(ctx, path, prompt)
	cmd.Dir = s.root
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		emit("error", err.Error())
		emit("done", "")
		return
	}
	cmd.Stderr = cmd.Stdout
	emit("log", "Launching "+exe+"…")
	if err := cmd.Start(); err != nil {
		emit("error", err.Error())
		emit("done", "")
		return
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		emit("delta", scanner.Text()+"\n")
	}
	if err := cmd.Wait(); err != nil {
		emit("error", "agent exited: "+err.Error())
	}
	emit("done", "")
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
