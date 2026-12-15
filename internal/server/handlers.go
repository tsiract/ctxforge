package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/tsiract/ctxforge/internal/agent"
	"github.com/tsiract/ctxforge/internal/rag"
	"github.com/tsiract/ctxforge/internal/store"
)

// ---- integrations ----

// integrationKinds is the closed set of tracker connectors ctxforge supports.
// It mirrors the connectors in internal/rag/tickets.go and the UI's TrackerKind,
// so a new tracker is added in exactly one place per layer.
var integrationKinds = []string{"jira", "confluence", "github", "gitlab", "trello"}

// errMissingRef marks a request that did not carry the ticket reference an
// import needs, so the handler can answer 400 rather than blame the upstream.
var errMissingRef = errors.New("missing ticket reference")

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
	GitHub     integrationView `json:"github"`
	GitLab     integrationView `json:"gitlab"`
	Trello     integrationView `json:"trello"`
}

// view maps a stored integration to its JSON shape. The store has one generic
// account slot (`email`): Jira/Confluence keep the login email there, while
// Trello keeps its public API key there because it has no email.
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
	get := func(id string) integrationView {
		it, _ := s.store.GetIntegration(id)
		return view(it)
	}
	writeJSON(w, http.StatusOK, integrationsView{
		Jira:       get("jira"),
		Confluence: get("confluence"),
		GitHub:     get("github"),
		GitLab:     get("gitlab"),
		Trello:     get("trello"),
	})
}

type integrationsPayload struct {
	Jira       integrationView `json:"jira"`
	Confluence integrationView `json:"confluence"`
	GitHub     integrationView `json:"github"`
	GitLab     integrationView `json:"gitlab"`
	Trello     integrationView `json:"trello"`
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
	}{
		{"jira", body.Jira},
		{"confluence", body.Confluence},
		{"github", body.GitHub},
		{"gitlab", body.GitLab},
		{"trello", body.Trello},
	}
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
	s.record("integration.save", "save integrations", "done", strings.Join(integrationKinds, ","), "")
	s.handleIntegrationsGet(w, r)
}

// verifyConnector makes the cheapest authenticated call a connector offers, so
// the user can confirm their credentials without importing anything.
func verifyConnector(ctx context.Context, kind string, it store.Integration) error {
	switch kind {
	case "jira":
		return rag.JiraConnector{BaseURL: it.BaseURL, Email: it.Email, APIToken: it.Token}.Verify(ctx)
	case "confluence":
		return rag.ConfluenceConnector{BaseURL: it.BaseURL, Email: it.Email, APIToken: it.Token}.Verify(ctx)
	case "github":
		return rag.GitHubConnector{BaseURL: it.BaseURL, Token: it.Token}.Verify(ctx)
	case "gitlab":
		return rag.GitLabConnector{BaseURL: it.BaseURL, Token: it.Token}.Verify(ctx)
	case "trello":
		return rag.TrelloConnector{BaseURL: it.BaseURL, Key: it.Email, Token: it.Token}.Verify(ctx)
	default:
		return fmt.Errorf("unknown integration %q", kind)
	}
}

func (s *Server) handleIntegrationVerify(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	if !slices.Contains(integrationKinds, kind) {
		writeErr(w, http.StatusNotFound, fmt.Errorf("unknown integration %q", kind))
		return
	}
	it, _ := s.store.GetIntegration(kind)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := verifyConnector(ctx, kind, it); err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	s.record("integration.verify", "verify "+kind, "done", it.BaseURL, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type importRequest struct {
	Key   string      `json:"key"`
	ID    string      `json:"id"`
	Scope store.Scope `json:"scope"`
}

// fetchTicket dispatches to the connector for one kind. Jira, GitHub and GitLab
// take a ticket ref in Key (e.g. PROJ-1, owner/repo#42, group/project#7);
// Confluence and Trello take an id in ID.
func fetchTicket(ctx context.Context, kind string, it store.Integration, body importRequest) (*rag.Document, error) {
	switch kind {
	case "jira":
		if strings.TrimSpace(body.Key) == "" {
			return nil, fmt.Errorf("%w: Jira issue key", errMissingRef)
		}
		return rag.JiraConnector{BaseURL: it.BaseURL, Email: it.Email, APIToken: it.Token}.FetchIssue(ctx, strings.TrimSpace(body.Key))
	case "confluence":
		if strings.TrimSpace(body.ID) == "" {
			return nil, fmt.Errorf("%w: Confluence page id", errMissingRef)
		}
		return rag.ConfluenceConnector{BaseURL: it.BaseURL, Email: it.Email, APIToken: it.Token}.FetchPage(ctx, strings.TrimSpace(body.ID))
	case "github":
		if strings.TrimSpace(body.Key) == "" {
			return nil, fmt.Errorf("%w: GitHub issue ref (owner/repo#42)", errMissingRef)
		}
		return rag.GitHubConnector{BaseURL: it.BaseURL, Token: it.Token}.FetchIssue(ctx, strings.TrimSpace(body.Key))
	case "gitlab":
		if strings.TrimSpace(body.Key) == "" {
			return nil, fmt.Errorf("%w: GitLab issue ref (group/project#7)", errMissingRef)
		}
		return rag.GitLabConnector{BaseURL: it.BaseURL, Token: it.Token}.FetchIssue(ctx, strings.TrimSpace(body.Key))
	case "trello":
		if strings.TrimSpace(body.ID) == "" {
			return nil, fmt.Errorf("%w: Trello card id", errMissingRef)
		}
		return rag.TrelloConnector{BaseURL: it.BaseURL, Key: it.Email, Token: it.Token}.FetchCard(ctx, strings.TrimSpace(body.ID))
	default:
		return nil, fmt.Errorf("unknown integration %q", kind)
	}
}

func (s *Server) handleIntegrationImport(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	if !slices.Contains(integrationKinds, kind) {
		writeErr(w, http.StatusNotFound, fmt.Errorf("unknown integration %q", kind))
		return
	}
	var body importRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid import request"))
		return
	}
	it, _ := s.store.GetIntegration(kind)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	doc, err := fetchTicket(ctx, kind, it, body)
	if err != nil {
		if errors.Is(err, errMissingRef) {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	doc.Scope = rag.Scope{ID: body.Scope.ID, Roles: body.Scope.Roles}
	info, err := s.process(ctx, doc)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	subject := strings.TrimSpace(body.Key)
	if subject == "" {
		subject = strings.TrimSpace(body.ID)
	}
	s.record("integration.import", "import "+kind, "done", subject, "")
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
	Name     string   `json:"name"`
	Status   string   `json:"status"` // present | missing
	Why      string   `json:"why,omitempty"`
	Bytes    int64    `json:"bytes,omitempty"`
	Children []string `json:"children,omitempty"`
}

// handleProgress compares the expected catalog against
// .ai-context/reconstruction/ so the UI can show documented work and gaps. A
// catalog document counts as present either as a non-empty `name.md` or as a
// same-named folder (its name without `.md`) that holds at least one non-empty
// `.md` file — the expansion form the skill can produce for a large document.
func (s *Server) handleProgress(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Join(s.root, ".ai-context", "reconstruction")
	found := map[string]int64{}
	folders := map[string][]string{}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				folders[e.Name()] = nonEmptyMarkdown(filepath.Join(dir, e.Name()), dir)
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
	expanded := 0
	for _, name := range reconstructionDocs {
		size, hasFile := found[name]
		if hasFile && size > 0 {
			docs = append(docs, progressDoc{Name: name, Status: "present", Bytes: size})
			present++
			continue
		}
		kids, hasFolder := folders[strings.TrimSuffix(name, ".md")]
		if hasFolder && len(kids) > 0 {
			docs = append(docs, progressDoc{Name: name, Status: "present", Children: kids})
			present++
			expanded += len(kids)
			continue
		}
		why := "not generated yet"
		switch {
		case hasFile:
			why = "file is empty"
		case hasFolder:
			why = "folder has no documents"
		}
		docs = append(docs, progressDoc{Name: name, Status: "missing", Why: why})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"outputDir": filepath.ToSlash(dir),
		"documents": docs,
		"present":   present,
		"total":     len(docs),
		"expanded":  expanded,
	})
}

// nonEmptyMarkdown walks a folder-style document and returns the non-empty
// `.md` files under it, as paths relative to the reconstruction dir with
// forward slashes, sorted so the UI renders them deterministically.
func nonEmptyMarkdown(folder, base string) []string {
	var out []string
	_ = filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		if info, ierr := d.Info(); ierr != nil || info.Size() == 0 {
			return nil
		}
		rel, rerr := filepath.Rel(base, p)
		if rerr != nil {
			return nil
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	slices.Sort(out)
	return out
}

// ---- models ----

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	names, err := s.pipeline.LLM.Tags(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"embedding": []string{},
			"chat":      []string{},
			"vision":    []string{},
			"warning":   "Cannot reach the local LLM: " + err.Error(),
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
		// The reasoning effort comes from the request, else the default set once
		// in Settings. It only reaches a tool that documents an effort flag; the
		// rest pick theirs interactively.
		effort := strings.TrimSpace(body.Effort)
		if effort == "" {
			effort = s.reasoningEffort()
		}
		s.record("analyze", "analyze with agent", "done", body.Model, "rag="+boolLabel(body.UseRAG)+" effort="+effort)
		s.runAgent(ctx, body.Model, effort, prompt, emit)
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
	err := s.pipeline.LLM.GenerateStream(ctx, model, prompt, func(delta string) error {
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
	vec, err := s.pipeline.LLM.Embed(embedCtx, model, truncate(query, 4000))
	if err != nil {
		return err
	}
	hits, err := s.searchKnowledge(ctx, truncate(query, 4000), vec, body.Roles, "", 5)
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

// runAgent streams the output of a local agent CLI. When the model names a
// documented registry target it launches that tool with a tool-aware argv —
// including the reasoning effort where the tool documents one — and otherwise
// launches the named executable with the prompt as a plain argument, so a
// custom or test command still runs.
func (s *Server) runAgent(ctx context.Context, model, effort, prompt string, emit func(string, string)) {
	model = strings.TrimSpace(model)
	if model == "" {
		emit("error", "no agent executable selected")
		emit("done", "")
		return
	}
	exe := model
	args := []string{prompt}
	a, known := agent.Find(model)
	if known && a.Executable == "" {
		emit("error", agent.InstallHint(model, a.Name))
		emit("done", "")
		return
	}
	if known {
		built, err := agent.LaunchArgs(a, effort, prompt)
		if err != nil {
			emit("error", err.Error())
			emit("done", "")
			return
		}
		exe = a.Executable
		args = built
	}
	path, err := exec.LookPath(exe)
	if err != nil {
		if known {
			emit("error", agent.InstallHint(model, a.Name))
		} else {
			emit("error", fmt.Sprintf("agent %q not found on PATH", exe))
		}
		emit("done", "")
		return
	}
	cmd := exec.CommandContext(ctx, path, args...)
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
