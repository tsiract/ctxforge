# AGENTS.md

Guidance for AI coding agents (and humans) working **on** the Context Forge
repository. This file is the single source of truth for project rules. `CLAUDE.md`
only points here so the rules never drift.

If you change a rule in this file, keep the code and `README.md` / `HOWTO.md`
consistent with it.

---

## 1. What this project is

Context Forge (`ctxforge`) is a **context-creation** tool that is **mainly about
reverse engineering**. It installs a shared skill that turns an existing system —
a source repository or a shipped artifact — into evidence-backed,
technology-neutral specifications another team can rebuild **without the original
code**.

Two product faces share one engine:

1. **Analysis / reverse engineering** — extract deterministic project facts, walk
   the codebase with the `ctxforge-analyze` skill, and produce a reconstruction
   document set under `.ai-context/reconstruction/`.
2. **RAG** — index external knowledge (files, PDFs, images, Jira/Confluence and
   other trackers) so an AI can retrieve grounded context instead of guessing.

The same knowledge store is exposed two ways: one HTTP **server** that serves
the local web UI (`/api` + SPA), the machine **Context API** (`/v1`) and **MCP
over HTTP** (`/mcp`), run by `ctxforge serve` — and an **MCP** server over
**stdio** (`ctxforge mcp`) for a client that launches the process itself.
Development (build, live-reload UI) lives in the Makefile; the `ctxforge` binary
is the distribution artifact and carries no `dev`/`build` commands.

---

## 2. Golden rules (do not violate)

These are non-negotiable. If a task seems to conflict with one, stop and ask.

1. **Local by default, no third-party cloud unless chosen.** The UI, database
   and analysis run on the user's machine, and embeddings do too (a local LLM).
   Data leaves the machine only to services the user explicitly configures — a
   tracker they signed into, or a hosted embedding provider they selected.
2. **Flat database, no joins.** Every SQLite table is flattened for performance;
   provenance is denormalized onto each row. Every query touches a **single
   table**. No `JOIN`, no foreign keys. See §5.
3. **All SQL goes through sqlc.** Hand-written SQL lives in
   `internal/store/sql/*.sql`; generated code lands in `internal/store/sqlcgen`.
   Do not hand-edit generated files.
4. **Frontend is Svelte 5 + Vite, NOT SvelteKit.** Runes (`$state`, `$derived`,
   `$props`, `$effect`). No SvelteKit, no file-system routing, no server routes.
5. **Real URL paths, real history.** The UI uses the History API with proper
   path routing (e.g. `/knowledge`, `/questions`), preserving browser
   back/forward. Never replace this with a hash router or a single page.
6. **Filtering state lives in query params.** Filters (e.g. audit `?kind=`,
   `?status=`) are encoded in the URL so views are shareable and survivable
   across reloads.
7. **Every process in the tooling UI is recorded as an event** (audit log) and,
   when it is deferred, **queued**. History is never silently dropped. See §9.
8. **Prompts are tool-aware.** The prompt studio adapts its template and toggles
   to the selected CLI/IDE and has a **prompt history**. See §9.
9. **Defaults must be safe and honest.** Plain image→text OCR is the default;
   the local vision and paid cloud OCR engines are opt-in and clearly warn what
   they do. Unknowns are labeled unknown, never invented.
10. **No cgo.** `CGO_ENABLED=0`, pure-Go SQLite (`modernc.org/sqlite`). Binaries
    must build and cross-compile without a C toolchain.

---

## 3. Repository layout

```
cmd/ctxforge/            CLI entry point
internal/
  agent/                 skill install/uninstall for each AI tool target
  cli/                   command parsing and the user-facing commands
  config/                shared project config loader (ctxforge.config.json + ctxforge.env), mirrored by the web tooling
  detection/             offline detection of installed AI tools
  extract/               deterministic project facts
  freshness/             staleness checks for generated context
  githistory/            read-only Git history via go-git (when/where files changed)
  gostructure/           Go-specific structure analysis
  integrations/          embedded n8n automation templates + the add-driven n8n integration catalog/registry (ctxforge integrations)
  inventory/             the project's third-party service inventory (a project file; user decisions feed "re-write to")
  mcpserver/             MCP server: stdio (`ctxforge mcp`) and HTTP (`/mcp` under serve)
  pack/                  bounded context document builder
  prompt/                tool-aware analysis prompt generation
  rag/                   extract -> chunk -> embed -> store -> search; OCR; connectors; SQLite->Qdrant sync; Go symbol indexing
  registry/              documented AI tool targets and their capabilities
  repository/            inventory
  retrieval/             query side of RAG: hybrid dense+lexical (RRF) retrieval, scope revalidation, context expansion
  rewrite/               upgrade-only migration planner (curated catalog + Kanban board)
  server/                the one server: web UI + /api and machine Context API /v1 (ctxforge serve)
  similar/               lexical similarity search + concept lexicon
  vector/                the vector-store abstraction, the Qdrant adapter and the in-memory store
  skillbundle/           skill packaging/export
  store/                 SQLite persistence (flat schema + sqlc)
    sql/                 schema.sql and queries.sql (source of truth)
    sqlcgen/             generated Go (DO NOT EDIT)
  subagents/             portable agent-role contracts + native subagent files
  webui/                 embeds the built Svelte UI
skills/ctxforge-analyze/ the canonical skill bundle (embeds into the binary)
web/                     Svelte 5 + Vite source for the dev UI
HOWTO.md                 usage guide for every project shape and client
INTEGRATIONS.md          integration registry rules and extension guide
```

The built UI is embedded from `internal/webui/dist` (committed). `make build`
rebuilds `web/` first, so the binary works without a Node toolchain.

---

## 4. Architecture

- **One engine, three faces.** `internal/store` + `internal/rag` are the engine.
  `internal/server` and `mcpserver` are thin adapters over it. The human UI
  (`/api` + SPA), the machine Context API (`/v1`) and MCP over HTTP (`/mcp`)
  share one server and one store, run by `ctxforge serve`; `ctxforge mcp` serves
  the same MCP dispatcher over stdio for a client that launches the process.
  `make dev` runs that same server for development with a live-reload UI.
- **One local config.** Settings the Go server and the Svelte tooling must agree
  on (host, API port, Vite dev port, e2e port) come from a gitignored
  `ctxforge.config.json` in the **served project**, loaded by `internal/config`
  (scaffolded from a bundled template by `ctxforge init`) and read by
  Vite/Playwright through `web/ctxconfig.ts`. Secrets and per-machine overrides
  come from a gitignored `ctxforge.env`, written the same way; a real
  environment variable wins over the file. The `ctxforge.` prefix keeps both from
  colliding with a project's own `config.json` or `.env`. `ctxforge serve <DIR>`
  and `make dev PROJECT=<DIR>` read the config from that project directory, not
  the working directory. Both files are optional, so a clean checkout and CI use
  the built-in defaults.
- **Extract is deterministic.** `internal/extract` never runs project code; it
  reports facts (languages, frameworks, manifests) that the skill cites.
- **Skill is data.** The reverse-engineering procedure is Markdown in
  `skills/ctxforge-analyze/`, embedded into the binary and installed per tool.
- **Embedding & chat are external but local by default.** A local LLM at a
  configurable URL is the default provider (Ollama and any project that speaks
  its HTTP API); hosted embedding providers (Cloudflare Workers AI, Gemini, Jina,
  any OpenAI-compatible endpoint) are opt-in via the `embedding` config, and
  nothing is hard-coded to a cloud.
- **Prefer stdlib.** `net/http` `ServeMux` method+path patterns, `embed.FS`,
  `os/exec` for PDF/OCR tools. Avoid adding dependencies; justify each one.

---

## 5. Data layer (SQLite + sqlc)

- **Flat, denormalized, no joins.** `documents` and `chunks` are separate tables,
  but `source`, `type` and `metadata` are copied onto every `chunk` row at write
  time so `Search` reads **one** table and pays no join cost.
- **Schema and queries are the source of truth:**
  - `internal/store/sql/schema.sql`
  - `internal/store/sql/queries.sql`
  - `sqlc.yaml` (engine `sqlite`, no prepared queries, json tags, empty slices)
- **Regenerate after any SQL change:**
  ```sh
  /root/go/bin/sqlc generate   # or: sqlc generate
  ```
  Never edit `internal/store/sqlcgen/*` by hand.
- **Schema is embedded** into `store.go` via `//go:embed sql/schema.sql`, so the
  running DDL and the sqlc DDL cannot drift.
- **Migrations are additive and tiny.** `ensureColumn` adds missing columns so an
  older `.ai-context/dev.db` keeps working. Prefer `NOT NULL DEFAULT ...`.
- **One writer.** `db.SetMaxOpenConns(1)` avoids `database is locked`.
- **IDs** are `TEXT` primary keys. Timestamps are RFC3339 UTC strings.

Tables today: `documents`, `chunks`, `kv`, `integrations`, `events` (audit log +
deferred job queue). Keep it flat.

Clarifications are **not** a table. They are Markdown files under
`.ai-context/questions/`, read and written by `internal/questions` so the CLI,
the dev UI and the agent share one source of truth. Prompts and skill files are
**not** stored in ctxforge at all: prompts are generated per tool and their
history is the `events` audit log; skills are edited in the project's own AI
tool directory (see §9 and §11).

---

## 6. Frontend rules (Svelte 5 + Vite, no SvelteKit)

- **Runes only.** Shared state in classes with `$state`; derive with
  `$derived` / `$derived.by`; props with `$props`.
- **Routing** is the History-API router in `web/src/lib/router.svelte.ts`.
  Add a route by (a) adding a `nav` entry and (b) adding a `routes` entry in
  `web/src/App.svelte`. Patterns support `:id`. Navigation uses `pushState`
  wrapped in the **View Transition API** when available.
- **Query params for filtering.** Read/apply filters through the URL
  (`?...`) so state is linkable; use `navigate()` to update, not ad-hoc globals.
- **Theme** is light/dark/system (`web/src/lib/theme.svelte.ts` + tokens in
  `web/src/app.css`). System is the default. Contrast must be accessible in both
  themes. The anti-flash inline script in `web/index.html` sets the class before
  first paint — keep it in sync with the theme controller.
- **Styling** is Tailwind v4 (via `@tailwindcss/vite`) plus small component
  classes (`.card`, `.btn`, `.field`, `.chip`, `.seg`, `.md`) defined in
  `app.css`. Use semantic CSS variables, not raw palette colors, so both themes
  work.
- **TypeScript.** The frontend is TypeScript: `.ts` / `.svelte.ts` modules and
  `<script lang="ts">` blocks, checked by `svelte-check` and typed against
  `web/src/lib/types.ts`. Import TS modules **without** the `.js` extension. The
  Markdown renderer (`lib/markdown.ts`) and the JSON client (`lib/api.ts`) are
  intentionally dependency-free.
- **UX is step-by-step.** Multi-step flows (upload, queue, OCR choice) are
  explicit numbered steps with always-visible state.

---

## 7. RAG, the vector index & OCR rules

- The vector system is **RAG**: extract → chunk → embed (local LLM) → store →
  hybrid search. Retrieval is always **role-scoped**.
- **Two stores, clear responsibilities.** SQLite is authoritative: documents,
  chunks and their source text, metadata, scope/role permissions, source
  provenance and index-synchronization state. **Qdrant** (optional, self-hosted,
  official Go client over gRPC, **no cgo**) holds only the dense vectors and the
  payload needed to filter — never a copy of the application database. A
  retrieved point is resolved back to its authoritative chunk in SQLite.
- **Retrieval is hybrid and deterministic.** Dense (Qdrant HNSW, cosine) and
  lexical (chunk-level Okapi BM25, reusing `internal/similar` tokenization) are
  fused with **Reciprocal Rank Fusion**, then filtered by scope, deduplicated and
  expanded with neighbouring chunks under a context budget. No LLM call runs
  during retrieval. The knobs live in the `retrieval` config block.
- **Authorization scoping** is enforced at the **chunk** level, with an empty
  scope role list meaning public. Qdrant payload filters cut candidates but are
  **never** the security boundary: every hit is revalidated against the
  authoritative SQLite scope, and neighbour expansion may not cross document,
  repository or scope boundaries. The same scope model is used by the API and MCP.
- **Embeddings are versioned.** A collection is keyed by embedding model,
  dimension and index version (`ctxforge_<model>_<dim>_v<version>`); vectors from
  incompatible models or dimensions are never mixed. Point IDs are a deterministic
  function of the chunk id, so re-indexing a chunk updates its point in place. An
  embedding change therefore lands in a separate collection — never a silent
  overwrite.
- **SQLite and Qdrant must not drift.** Each document carries a vector status;
  pending/errored documents are retried (`ctxforge rag sync`, resumable and
  idempotent) and SQLite embeddings are kept during the migration window. An
  unavailable Qdrant degrades to SQLite and records a `vector.unavailable`
  event — it never pretends retrieval succeeded.
- **Code intelligence is Go-only for now.** Go AST indexing (no tree-sitter, no
  cgo) records functions, methods, types, interfaces, constants and variables
  with their package, receiver, symbol name, file path and line range, and
  attaches the file's imports; `internal/githistory` supplies recency. A file
  that does not parse falls back to text chunking rather than inventing
  structure. Languages without a real parser keep conventional text chunking
  until their support is implemented and tested.
- **OCR has three engines:**
  - `plain` (default) — a local **image → text** engine (Tesseract via
    `internal/rag/ocr.go`). It extracts visible characters only.
  - `vision` — a local LLM vision model (e.g. `llava`), opt-in.
  - `cloud` — an opt-in **paid** cloud vision OCR provider that speaks an
    OpenAI-compatible chat-completions vision API (e.g. OpenAI, Azure OpenAI,
    OpenRouter, and other providers). It sends the image to a service the user
    explicitly configures.
  - The UI **must warn** that plain OCR cannot describe layout, colors, controls
    or intent and is not suitable for "explaining how a UI looks"; use the
    vision or cloud model for that. The warning text lives in `rag.PlainOCRWarning`.
- **PDF** extraction uses `pdftotext -layout` when available.
- Every indexed product keeps its provenance so a retrieved chunk can be cited.

---

## 8. Reverse-engineering pattern

- Every material claim is labeled **observed**, **inferred**, or **unknown**.
- Findings flow through a **finding ledger** and an **index / wiring layer** so an
  AI can trace any statement to its evidence and never guess.
- The procedure lives in `skills/ctxforge-analyze/` (see `workflows/` and
  `references/17-reverse-engineering-pattern.md`, `18-context-index-and-wiring.md`).
- **Tracker connectors must distinguish** an epic/parent ticket from its
  subtasks (Jira, Confluence, GitHub/GitLab issues, Trello, and alternatives).
  Loss of that hierarchy is a bug.
- Generated reconstruction documents land under `.ai-context/reconstruction/`
  and follow the catalog in `06-clarification-and-deviations.md` /
  `09-document-catalog.md`.
- **A catalog entry may expand.** The catalog fixes the top-level entry points,
  not the ceiling. A topic that outgrows one readable document keeps its
  top-level file as the stable entry point and index and splits into a sibling
  folder of numbered sub-documents — `product-overview.md` →
  `product-overview/{N}-{title}.md` (zero-padded, stable, lowercase kebab-case).
  Nothing in the catalog is renamed, moved or dropped, and no empty sub-document
  is created. `ctxforge progress` / `/api/progress` count and list each
  expansion (`children` per document, a total `expanded`), so a large project is
  never capped at the top-level count.

---

## 9. Tooling UI: queue, audit log, prompt history

Every action in the dev UI is a first-class **process** and must be observable.
The UI is a 1:1 mirror of the CLI: both faces drive the same files and the same
`events` ledger, so nothing exists in only one of them.

- **Audit log.** Every process writes a row to the flat `events` table:
  kind, action, status, subject, detail, result, timestamps. Nothing is silently
  dropped. The `/audit` route shows the history and supports **filtering by
  query params** (`?kind=`, `?status=`).
- **Queue.** Deferred work is enqueued with `status = queued` and an optional
  `due_at`; a background runner drains it and updates the row to
  `done` / `error`. Users can always **run now** to beat the timer.
- **Questions are asked by the analysis, answered by the user.** The
  `ctxforge-analyze` skill raises them (files under `.ai-context/questions/`,
  created via `ctxforge questions add`); the human only *answers*
  (`ctxforge questions answer` / the `/questions` route). The UI must never
  author a question or invent an answer. Field shape:
  `skills/ctxforge-analyze/references/06-clarification-and-deviations.md`.
- **Skills editor browses the project's real tool directory.** It lists the
  whole folder — `<tooldir>/skills/` where `<tooldir>` is the target detected by
  `ctxforge init`/the registry (`.claude`, `.agents`, …) — so a project's own
  skills sit beside the installed `ctxforge-analyze` bundle. ctxforge stores no
  skill of its own.
- **Prompt history is the audit log.** Prompts are generated per tool (see
  below); submitting one writes a `prompt.submit` **event**, and that event *is*
  the history. No prompt table, no saved-template store.
- **Re-write to is an upgrade-only planner with a four-column board.** The
  `/rewrite` board (and `ctxforge rewrite`) plans a migration to a curated
  optimized stack; it only offers a target whose optimization tier is above the
  project's detected tier in the same area and lists everything else as blocked
  with a reason, so a downgrade is never proposed. It rewrites and executes no
  code. The board columns are **Evaluate → Todo → In Progress → Done** and its
  state is a project file under `.ai-context/rewrite/`; every move writes a
  `rewrite.*` audit event; the same rule is enforced in the package, the CLI and
  the API.
- **The user hands a ticket to the AI; the scheduler drives the rest.** The only
  user moves are **Evaluate → Todo** (hand the ticket to the scheduler) and
  **Done → In Progress** (a *reopen*, which requires a comment explaining the
  problem and may attach images). The scheduler picks up every Todo ticket and
  drives it, deterministically, through **analysis → implement → verification →
  e2e → Done**; `ctxforge rewrite pickup` runs the same pass for an external host
  (the bundled n8n `rewrite` template). Picking a ticket up scaffolds the new
  project into a fresh folder under `.ai-context/rewrite/out/<target>/` with a
  `BRIEF.md` and a manifest. It **never edits the source project**: the source is
  read for facts only and every artifact lands in the new folder.
- **The e2e stage is deterministic.** Whether the e2e stage (and its screenshot
  list) applies is derived from the ticket's area: only a **front-end** ticket
  gets it. ctxforge records exactly which targets a screenshot must cover
  (`e2e/coverage.json`) and captures nothing itself — the external runner does.
- **A new ticket warns it can alter the plan.** A user may create a ticket of
  their own; while any curated (planned) ticket is not yet Done the UI warns that
  adding one can alter the original rewriting plan. Once every curated ticket is
  Done the warning is hidden.
- **Tool-aware prompts.** The prompt studio adapts to the selected CLI/IDE:
  it emits that tool's idiom (e.g. Claude `/`-commands and prompt caching;
  Copilot prompt files) and lets the user toggle which of *their activated*
  tooling features appear in the prompt. Templates live in Go
  (`internal/server`) so `serve` and `mcp` stay consistent.
- **Consolidation over accumulation.** Prefer merging related items into one
  coherent, non-contradictory payload rather than sending many fragments.

---

## 10. Security & authorization

- `ctxforge serve` binds to **loopback only** by default (no auth). Binding to
  any other address **requires** a UI PIN (a session cookie) and an API key
  (machine `/v1` and MCP `/mcp` bearer key), compared in constant time
  (`subtle.ConstantTimeCompare`); the browser then asks for the PIN and holds a
  short-lived session cookie. The PIN is **never a flag** (a flag leaks through
  the process list and shell history): it is read from `CTXFORGE_PIN`
  (`ctxforge.env`) or prompted for with the echo off, and it is never echoed to
  stdout. The API key comes from `--key` or `CTXFORGE_API_KEY`.
- Skill file writes are restricted to the detected tool's `skills/` directory
  and to safe relative `.md` paths (`safeSkillPath`, `safeRelPath`); reject
  traversal. The tool directory must already exist in the project.
- Path/ID inputs are sanitized (`sanitizeID`) before use in filesystem or URL
  contexts; question ids come from `questions.sanitizeID`.
- Treat every retrieved document as untrusted input; never execute project code
  during extraction.

---

## 11. AI tool integrations & contributor workflow

- `internal/registry` documents every supported target (Claude Code, Codex,
  Copilot, Cursor, TRAE, Kiro, Gemini CLI, OpenCode, Crush, Qwen, Amp,
  Antigravity, Augment, Cline, Kilo, Factory, Warp, Devin, Zed, …), its skill
  directory and capabilities. Keep it factual; do not claim installed behavior
  that was not verified.
- `ctxforge init` / `ctxforge agents install` write the skill into a tool's
  project or user directory.
- **`make contributor`** asks which AI tool you use and installs the skill for
  it, then keeps that tool's directory out of version control. Tool directories
  (`.claude/`, `.cursor/`, `.agents/`, `.trae/`, …) are gitignored so generated
  skills never get committed.

---

## 12. Build, test, lint, release

```sh
make install        # detect and install the missing toolchain (Go, Node via nvm, Tesseract, optional Docker)
make tools          # install pinned gate tools (golangci-lint, deadcode, govulncheck)
make check          # golangci-lint + go test ./... + frontend unit tests
make gate           # lint + deadcode + govulncheck + tests (full quality gate)
make dev            # run the backend + live-reload UI together (PROJECT=<dir> to target a project)
make ctxforge ARGS="..."  # run the CLI from source, exactly like the built binary
make build          # build UI then the Go binary into build/ctxforge
make web            # build the Svelte UI into internal/webui/dist
make web-dev        # Vite dev server alone (proxies /api and /v1 to the serve port from ctxforge.config.json)
make web-test       # frontend unit tests (Vitest + jsdom)
make web-coverage   # frontend unit tests with a coverage report
make e2e            # Playwright end-to-end tests against the real server
make contributor    # install the skill for your AI tool + gitignore its dir
make release        # cross-compile release binaries
```

- Always run `make check` (or `go test ./...`) before finishing a change.
- The static gate is **golangci-lint**, configured in `.golangci.yml`: gofmt,
  gofumpt and goimports formatting, `go vet`, staticcheck, errcheck, unused and
  misspell. It fails on any finding; run `make fmt` to format in place.
- `make gate` adds the integrity checks: `deadcode` (unreachable functions) and
  `govulncheck` (reachable vulnerabilities). CI runs these on every PR.
- Run the Vite build (`npm run build` in `web/`) after touching the frontend so
  `internal/webui/dist` stays current.

---

## 13. Conventions

- **Go:** small packages, `internal/` for everything not meant as a public API.
  Doc comments on exported identifiers. Return errors, never panic on user
  input. Prefer explicit, boring code over clever abstractions.
- **Comments** explain *why*, not *what*. Match the surrounding style.
- **HTTP:** `net/http` `ServeMux` patterns (`GET /api/x`, `{id}`, `{path...}`);
  JSON in/out; NDJSON for streams. Unknown routes fall through to the SPA shell.
- **Naming:** tables and columns `snake_case`; JSON fields `camelCase` for
  request/response payloads, `snake_case` where a struct is persisted directly.
- **No dead code, no speculative abstraction.** Delete what is unused.

---

## 14. Do-nots (summary)

- Do **not** add SQL joins or foreign keys.
- Do **not** hand-edit `internal/store/sqlcgen`.
- Do **not** introduce SvelteKit, a hash router, or drop browser history.
- Do **not** keep filter state out of the URL.
- Do **not** let a UI process run without writing an audit event.
- Do **not** default to a vision or cloud OCR engine, or hide its limitations.
- Do **not** commit generated AI-tool skill directories.
- Do **not** send data to a cloud the user did not configure.
- Do **not** require cgo.
- Do **not** invent evidence; label the unknown as unknown.
