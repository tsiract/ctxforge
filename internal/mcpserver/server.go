// Package mcpserver implements a Model Context Protocol server.
//
// It exposes the Context Forge knowledge store as tools so an AI assistant can
// retrieve project context and cite it, over two transports that share one
// dispatcher: newline-delimited JSON-RPC over stdio (Serve) for a client that
// launches the process, and the Streamable HTTP transport (HTTP) so a single
// `ctxforge serve` can also answer MCP at /mcp. It also documents how to call
// the external HTTP Context API (package server) for clients that prefer HTTP.
package mcpserver

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/tsiract/ctxforge/internal/rag"
	"github.com/tsiract/ctxforge/internal/retrieval"
	"github.com/tsiract/ctxforge/internal/store"
)

const (
	protocolVersion = "2024-11-05"
	serverName      = "ctxforge"
	serverVersion   = "0.1.0-dev"
)

// Config configures the MCP server.
type Config struct {
	StorePath      string
	LLMURL         string
	EmbeddingModel string
	APIBase        string // external Context API base URL, surfaced by the context_api tool
	Root           string
	// EmbedChain / EmbedStrategy / EmbedDailyLimit select the embedding
	// provider chain, mirroring the "embedding" block of ctxforge.config.json.
	// An empty chain keeps the built-in local Ollama path.
	EmbedChain      []rag.EmbedConfig
	EmbedStrategy   string
	EmbedDailyLimit map[string]int
	// Searcher is the shared retrieval pipeline. When set (serve reuses one
	// searcher for the UI, /api, /v1 and MCP), search_context routes through it;
	// when nil the MCP server falls back to the SQLite brute-force path, which
	// keeps a standalone `ctxforge mcp` and direct-construction tests working.
	Searcher *retrieval.Searcher
}

// Server answers MCP requests against the local knowledge store.
type Server struct {
	store      *store.Store
	pipeline   *rag.Pipeline
	embedModel string
	apiBase    string
	root       string
	searcher   *retrieval.Searcher
	ownsStore  bool
}

// New opens the store and prepares the server.
func New(cfg Config) (*Server, error) {
	st, err := store.Open(cfg.StorePath)
	if err != nil {
		return nil, err
	}
	s := newServer(st, cfg)
	s.ownsStore = true
	return s, nil
}

// NewWithStore prepares a server that shares an already-open store. The caller
// keeps ownership: Close will not close a store it did not open, so `serve` can
// reuse one store connection for the UI, the HTTP API and MCP at once.
func NewWithStore(st *store.Store, cfg Config) *Server {
	return newServer(st, cfg)
}

func newServer(st *store.Store, cfg Config) *Server {
	llmURL := cfg.LLMURL
	if llmURL == "" {
		// `ollamaUrl` is the historical KV key for the local LLM URL.
		if v, err := st.GetKV("ollamaUrl", ""); err == nil && v != "" {
			llmURL = v
		}
	}
	if llmURL == "" {
		llmURL = "http://localhost:11434"
	}
	model := cfg.EmbeddingModel
	if model == "" {
		model = "nomic-embed-text"
	}
	base := cfg.APIBase
	if base == "" {
		base = "http://127.0.0.1:7717"
	}
	// Embeddings run through the configured provider chain, with the store as
	// the daily usage ledger. An empty chain resolves to local Ollama; the
	// CLI validates the chain before construction, so the fallback keeps a
	// standalone or direct-construction server working without error plumbing.
	pipeline, perr := rag.NewPipelineWithRouter(rag.RouterConfig{
		Chain:      cfg.EmbedChain,
		Strategy:   cfg.EmbedStrategy,
		Store:      st,
		DailyLimit: cfg.EmbedDailyLimit,
	}, llmURL)
	if perr != nil {
		pipeline = rag.NewPipeline(llmURL)
	}
	return &Server{
		store:      st,
		pipeline:   pipeline,
		embedModel: model,
		apiBase:    strings.TrimRight(base, "/"),
		root:       cfg.Root,
		searcher:   cfg.Searcher,
	}
}

// Close releases the store, but only if this server opened it.
func (s *Server) Close() error {
	if !s.ownsStore {
		return nil
	}
	return s.store.Close()
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Serve reads newline-delimited JSON-RPC messages and writes replies. Requests
// without an id (notifications) produce no response, per the MCP stdio transport.
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 8<<20)
	enc := json.NewEncoder(out)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(response{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
			continue
		}
		resp := s.dispatch(req)
		if len(req.ID) == 0 {
			continue
		}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

// HTTP serves one JSON-RPC message per POST: the MCP Streamable HTTP transport.
// Every reply is application/json. A request without an id is a notification, so
// it is applied and answered with 202 Accepted and no body. Requests from a
// single client are independent, so the endpoint keeps no session state.
func (s *Server) HTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		http.Error(w, "read body", http.StatusBadRequest)
		return
	}
	var req request
	if err := json.Unmarshal(body, &req); err != nil {
		writeRPC(w, http.StatusOK, response{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
		return
	}
	if len(req.ID) == 0 {
		_ = s.dispatch(req)
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeRPC(w, http.StatusOK, s.dispatch(req))
}

func writeRPC(w http.ResponseWriter, status int, resp response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) dispatch(req request) response {
	resp := response{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		resp.Result = s.initializeResult()
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": toolDefinitions()}
	case "tools/call":
		resp.Result = s.callTool(req.Params)
	default:
		resp.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
	return resp
}

func (s *Server) initializeResult() map[string]any {
	return map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      map[string]any{"name": serverName, "version": serverVersion},
		"instructions":    s.instructions(),
	}
}

// instructions tells the assistant what these tools are for and how to reach the
// HTTP Context API for anything the tools do not cover.
func (s *Server) instructions() string {
	return strings.Join([]string{
		"Context Forge supplies reverse-engineering context for this project: indexed",
		"documents, tickets and notes stored locally in SQLite.",
		"",
		"Tools:",
		"  search_context  semantic search; every hit carries source/type/metadata.",
		"  list_documents  inventory of what has been indexed.",
		"  get_document    full record for one document or ticket.",
		"  ticket_index    tickets grouped as epic/parent/subtask/task with wiring.",
		"  context_api     how to call the external HTTP API for more context.",
		"",
		"Ground every claim in returned hits and cite document_id, source and type.",
		"Do not invent values that are absent from the hits.",
		"",
		"For richer or programmatic access, call the HTTP Context API at " + s.apiBase + ".",
		"Run `ctxforge serve` to start it, then use the context_api tool for the full schema.",
	}, "\n")
}

func toolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "search_context",
			"description": "Semantic search over the project's indexed documents and tickets. Returns scored chunks with source, type and metadata for citation.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Natural-language query."},
					"roles": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "User roles for RBAC-scoped results."},
					"limit": map[string]any{"type": "integer", "description": "Maximum hits (default 8)."},
				},
				"required": []string{"query"},
			},
		},
		{
			"name":        "list_documents",
			"description": "List every indexed document with its id, source, type, chunk count and metadata.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "get_document",
			"description": "Return the stored record (including metadata) for a single document or ticket by id.",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{"id": map[string]any{"type": "string", "description": "Document id."}},
				"required":   []string{"id"},
			},
		},
		{
			"name":        "ticket_index",
			"description": "Return tickets grouped by hierarchy (epic, parent, subtask, task) with parent and epic wiring, so an agent can tell a container ticket from its subtasks.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "context_api",
			"description": "Describe the external HTTP Context API: endpoints, authentication and examples for retrieving more project context.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
}

func (s *Server) callTool(params json.RawMessage) map[string]any {
	var call struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &call); err != nil {
		return toolError("invalid tool call: " + err.Error())
	}
	switch call.Name {
	case "search_context":
		return s.toolSearch(call.Arguments)
	case "list_documents":
		return s.toolListDocuments()
	case "get_document":
		return s.toolGetDocument(call.Arguments)
	case "ticket_index":
		return s.toolTicketIndex()
	case "context_api":
		return textResult(s.apiDoc())
	default:
		return toolError("unknown tool: " + call.Name)
	}
}

func (s *Server) toolSearch(raw json.RawMessage) map[string]any {
	var args struct {
		Query string   `json:"query"`
		Roles []string `json:"roles"`
		Limit int      `json:"limit"`
	}
	_ = json.Unmarshal(raw, &args)
	if strings.TrimSpace(args.Query) == "" {
		return toolError("query is required")
	}
	if args.Limit <= 0 {
		args.Limit = 8
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	vec, embedErr := s.pipeline.LLM.Embed(ctx, s.embedModel, args.Query)
	if embedErr != nil {
		// The corpus is already embedded, so only the query embedding failed.
		// Answer lexically rather than failing the tool call.
		vec = nil
	}
	// Prefer the shared hybrid pipeline; fall back to the SQLite brute-force
	// path when this server was constructed without a searcher.
	if s.searcher != nil {
		hits, degraded, serr := s.searcher.Search(ctx, retrieval.Request{
			Vector: vec,
			Text:   args.Query,
			Roles:  args.Roles,
			Limit:  args.Limit,
		})
		if serr != nil {
			return toolError(serr.Error())
		}
		var note string
		switch {
		case embedErr != nil:
			note = fmt.Sprintf("[degraded: query embedding unavailable (%v); results are lexical-only]\n", embedErr)
		case degraded:
			note = "[degraded: vector store unavailable; answered from the SQLite index]\n"
		}
		return textResult(note + formatHits(hits))
	}
	if embedErr != nil {
		return toolError("embedding query failed: " + embedErr.Error())
	}
	hits, err := s.store.Search(vec, args.Roles, args.Limit)
	if err != nil {
		return toolError(err.Error())
	}
	return textResult(formatHits(hits))
}

func (s *Server) toolListDocuments() map[string]any {
	docs, err := s.store.ListDocuments()
	if err != nil {
		return toolError(err.Error())
	}
	return textResult(toJSON(docs))
}

func (s *Server) toolGetDocument(raw json.RawMessage) map[string]any {
	var args struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &args)
	if strings.TrimSpace(args.ID) == "" {
		return toolError("id is required")
	}
	docs, err := s.store.ListDocuments()
	if err != nil {
		return toolError(err.Error())
	}
	for _, d := range docs {
		if d.ID == args.ID {
			return textResult(toJSON(d))
		}
	}
	return toolError("document not found: " + args.ID)
}

var ticketTypes = map[string]bool{"jira": true, "github": true, "gitlab": true, "trello": true}

func (s *Server) toolTicketIndex() map[string]any {
	docs, err := s.store.ListDocuments()
	if err != nil {
		return toolError(err.Error())
	}
	groups := map[string][]store.DocumentInfo{
		rag.KindEpic:    {},
		rag.KindParent:  {},
		rag.KindSubtask: {},
		rag.KindTask:    {},
	}
	for _, d := range docs {
		if !ticketTypes[d.Type] {
			continue
		}
		kind := d.Metadata["kind"]
		if _, ok := groups[kind]; !ok {
			kind = rag.KindTask
		}
		groups[kind] = append(groups[kind], d)
	}
	return textResult(toJSON(map[string]any{"groups": groups}))
}

// apiDoc is the human/agent-readable description of the HTTP Context API.
func (s *Server) apiDoc() string {
	return strings.Join([]string{
		"# Context Forge HTTP Context API",
		"",
		"Start it with: ctxforge serve [--host HOST] [--port N] [--key KEY] [--store FILE]",
		"Base URL: " + s.apiBase,
		"Auth: Authorization: Bearer <key>  (or X-API-Key: <key>) when --key is set.",
		"",
		"Endpoints:",
		"  GET  /v1/health                 liveness, chunk count (no auth)",
		"  GET  /v1                        machine-readable API description",
		"  GET  /v1/documents              list indexed documents",
		"  GET  /v1/documents/{id}         one document",
		"  GET  /v1/tickets                tickets grouped epic/parent/subtask/task",
		"  POST /v1/search                 {\"text\":\"...\",\"roles\":[],\"limit\":8}",
		"  POST /v1/index                  {\"id\":\"..\",\"type\":\"text\",\"content\":\"..\",\"scope\":{\"id\":\"\",\"roles\":[]}}",
		"",
		"Examples:",
		"  curl -s " + s.apiBase + "/v1/search -H 'Authorization: Bearer KEY' \\",
		"       -d '{\"text\":\"how does auth work\",\"limit\":5}'",
		"  curl -s " + s.apiBase + "/v1/tickets -H 'Authorization: Bearer KEY'",
		"",
		"Every search hit carries document_id, source, type and metadata; cite them.",
	}, "\n")
}

func textResult(text string) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
	}
}

func toolError(text string) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": true,
	}
}

func toJSON(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

func formatHits(hits []store.Hit) string {
	if len(hits) == 0 {
		return "No results."
	}
	var b strings.Builder
	for i, h := range hits {
		fmt.Fprintf(&b, "--- hit %d (score %.3f) ---\n", i+1, h.Score)
		fmt.Fprintf(&b, "document_id: %s\n", h.DocumentID)
		if h.Type != "" {
			fmt.Fprintf(&b, "type: %s\n", h.Type)
		}
		if h.Source != "" {
			fmt.Fprintf(&b, "source: %s\n", h.Source)
		}
		if len(h.Metadata) > 0 {
			fmt.Fprintf(&b, "metadata: %s\n", formatMeta(h.Metadata))
		}
		b.WriteString(h.Content)
		b.WriteString("\n\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func formatMeta(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+m[k])
	}
	return strings.Join(parts, " ")
}
