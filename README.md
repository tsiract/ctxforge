<p align="center">
  <img src="logo.svg" alt="Context Forge Logo" width="200" />
</p>

# Context Forge

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go" alt="Go Version" />
  <img src="https://img.shields.io/badge/License-MIT-green?style=flat-square" alt="License" />
  <img src="https://img.shields.io/badge/focus-reverse--engineering-6f42c1?style=flat-square" alt="Reverse Engineering" />
  <img src="https://img.shields.io/badge/RAG-Enabled-blueviolet?style=flat-square" alt="RAG Enabled" />
  <img src="https://img.shields.io/badge/MCP-server-black?style=flat-square" alt="MCP Server" />
</p>

Context Forge is mainly a **context-creation** project, and mainly a **reverse-engineering** one. It installs a shared skill that turns an existing system — source repository or shipped artifact — into evidence-backed, technology-neutral specifications another team can rebuild **without the original code**.

> **The flow:** `init` installs the skill → `analyze` runs the agent → the agent uses `extract`/`search`/`pack` as evidence → writes `reconstruction/` specs → the analysis asks `questions` you answer → `rag` adds external knowledge → `ctxforge serve` exposes it all → `rewrite` plans an upgrade and hands the recreation to an AI in a fresh folder.

## Core Features

- **Reverse-engineering pattern (REA-aligned)**: every claim is labeled observed, inferred or unknown; a finding ledger and an index/wiring layer let an AI trace any statement to its evidence and never guess.
- **Project Facts**: deterministic extraction of languages, frameworks, and manifests.
- **Lexical Search**: model-less, local ranking of files by similarity.
- **Git-aware history**: reads commits with a bundled Go Git library (no external `git`, read-only) to record when files were created, changed or deleted, and boosts active files.
- **RAG System**: multi-modal (PDF, Image OCR) vector retrieval with role-based scoping.
- **Tracker Connectors**: Jira, Confluence, GitHub, GitLab and Trello, distinguishing epics and parent tickets from subtasks.
- **Subagents**: portable role contracts (researcher, documenter, coder, reviewer, operator) written as native files for the targets whose format is documented.
- **Automation host integrations**: importable n8n workflow templates; ctxforge stays the local compute step while the host owns triggers and delivery.
- **Tool-aware prompts**: `ctxforge prompt show --tool NAME` renders each CLI/IDE its own idiom, with history kept in the audit log.
- **Re-write to (upgrade-only)**: a Kanban board that plans a migration to an optimized stack (Rust, Go, sqlc, Svelte 5 + Vite, Cloudflare Workers/Pages, Tauri, Kotlin/Swift). It only offers upgrades over the stack you already use and never proposes a downgrade; it plans, and rewrites no code.
- **Use it from your own AI**: one HTTP server (`ctxforge serve`) serves the web UI, the human API and the machine Context API (`/v1`) over the same knowledge store; `ctxforge mcp` adds an MCP server.
- **Agent Skills**: seamless integration with Claude, Copilot, Cursor, TRAE, and more.

## Getting Started

```sh
# Install the reverse-engineering skill
ctxforge init --agent trae

# Extract project context
ctxforge extract --output facts.json

# Plan a migration to a more optimized stack (upgrades only, no code rewritten)
ctxforge rewrite suggest

# Index external knowledge (docs, wikis, tickets) and query it
ctxforge rag upload --file design.pdf --scope "internal:admin"
ctxforge rag github --ref owner/repo#42
ctxforge rag query --text "architecture" --roles "admin"

# Build the distribution binary (compiles the Svelte UI + Go binary), then serve
make build        # -> build/ctxforge
ctxforge serve    # web UI + human API + Context API (/v1) on 127.0.0.1:7717

# Expose the knowledge store to your own AI
ctxforge mcp      # MCP server (stdio)

# Develop ctxforge itself: backend + live-reload UI (loopback-only)
make dev
```

`serve` runs one server for everything: the web UI, its JSON API and the machine
Context API (`/v1`). It binds to `127.0.0.1` by default; to expose it on a
network address you must pass `--pin <password>` (for the UI) and `--key
<secret>` (for `/v1`). The `ctxforge` binary is the distribution artifact;
development lives in the Makefile — `make dev` runs the backend and a
live-reload UI together, `make build` compiles both from source, and `make
ctxforge ARGS="..."` runs the CLI from source.

## Subagents and automation

Subagents are optional helper agents a main agent delegates to. Support differs
per tool, so ctxforge separates a portable contract from the native files:

```sh
ctxforge subagents list                          # roles and per-target support
ctxforge subagents install --agent claude --main-model sonnet --set coder=haiku
ctxforge integrations list                       # n8n workflow templates
ctxforge integrations install --name search,pack
ctxforge history --format json                   # git-aware file history
ctxforge prompt show --tool claude               # tool-aware analysis prompt
```

The roles (researcher, documenter, coder, reviewer, operator) live in the skill,
not in ctxforge; each is a title, summary, instructions, a model tier and a
capability set written to `.ai-context/agents/roles.md`. Model tiers
(`small`, `balanced`, `large`, `inherit`) map to a tool's own models. Native
files are written only for the seven targets whose format is documented. An
automation host such as n8n owns triggers and delivery; `integrations install`
writes editable templates to `.ai-context/integrations/n8n/` that are never
overwritten once edited. See
[integration design and limitations](INTEGRATIONS.md).

Detailed documentation and examples are available in [HOWTO.md](HOWTO.md).

## Development

```sh
make tools   # install the pinned quality-gate tools
make check   # static analysis + Go tests + frontend unit tests
make gate    # full quality gate: lint, dead code, vulnerabilities, tests
make dev     # run the backend + live-reload UI together
make build   # compile the Svelte UI + the distribution binary
make web-test     # frontend unit tests (Vitest + jsdom)
make web-coverage # frontend unit tests with a coverage report
make e2e          # Playwright end-to-end tests against the real server
```

The test suite has three tiers: Go unit/functional tests (`go test ./...`),
Vitest unit tests for the Svelte UI (`make web-test`), and Playwright
end-to-end tests that drive the embedded SPA plus the real `/api` and `/v1`
endpoints (`make e2e`, one-time `npx playwright install chromium` required).

See [TASKS.md](TASKS.md) for roadmap and status.
