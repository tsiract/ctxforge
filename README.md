<p align="center">
  <img src="web/public/logo.svg" alt="Context Forge Logo" width="200" />
</p>

# Context Forge

<p align="center">
  <a href="https://github.com/tsiract/ctxforge/actions/workflows/ci.yml"><img src="https://github.com/tsiract/ctxforge/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI" /></a>
  <a href="https://goreportcard.com/report/github.com/tsiract/ctxforge"><img src="https://goreportcard.com/badge/github.com/tsiract/ctxforge" alt="Go Report Card" /></a>
  <img src="https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go" alt="Go Version" />
  <img src="https://img.shields.io/badge/License-MIT-green?style=flat-square" alt="License" />
  <a href="https://github.com/tsiract/ctxforge/pulls"><img src="https://img.shields.io/badge/PRs-welcome-brightgreen?style=flat-square" alt="PRs Welcome" /></a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/code%20style-gofmt-00ADD8?style=flat-square" alt="Code Style: gofmt" />
  <img src="https://img.shields.io/badge/golangci--lint-clean-2b8a3e?style=flat-square&logo=go" alt="golangci-lint" />
  <img src="https://img.shields.io/badge/security-gosec-2b8a3e?style=flat-square&logo=go" alt="gosec" />
  <img src="https://img.shields.io/badge/govulncheck-0%20vulnerabilities-2b8a3e?style=flat-square&logo=go" alt="govulncheck" />
  <img src="https://img.shields.io/badge/deadcode-none-2b8a3e?style=flat-square&logo=go" alt="deadcode" />
</p>

<p align="center">
  <img src="https://img.shields.io/badge/TypeScript-6-3178C6?style=flat-square&logo=typescript&logoColor=white" alt="TypeScript" />
  <img src="https://img.shields.io/badge/svelte--check-0%20errors-FF3E00?style=flat-square&logo=svelte" alt="svelte-check" />
  <img src="https://img.shields.io/badge/eslint-clean-4B32C3?style=flat-square&logo=eslint" alt="ESLint" />
  <img src="https://img.shields.io/badge/prettier-formatted-F7B93E?style=flat-square&logo=prettier" alt="Prettier" />
  <img src="https://img.shields.io/badge/eslint--plugin--security-clean-2b8a3e?style=flat-square" alt="eslint-plugin-security" />
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Svelte-5-FF3E00?style=flat-square&logo=svelte" alt="Svelte 5" />
  <img src="https://img.shields.io/badge/Vite-6-646CFF?style=flat-square&logo=vite" alt="Vite" />
  <img src="https://img.shields.io/badge/Tailwind-4-06B6D4?style=flat-square&logo=tailwindcss" alt="Tailwind CSS" />
  <img src="https://img.shields.io/badge/SQLite-Flat%20Schema-003B57?style=flat-square&logo=sqlite" alt="SQLite" />
  <img src="https://img.shields.io/badge/Vitest-unit%20tests-6E9F18?style=flat-square&logo=vitest" alt="Vitest" />
  <img src="https://img.shields.io/badge/Playwright-e2e-2EAD33?style=flat-square&logo=playwright" alt="Playwright" />
</p>

<p align="center">
  <img src="https://img.shields.io/badge/focus-reverse--engineering-6f42c1?style=flat-square" alt="Reverse Engineering" />
  <img src="https://img.shields.io/badge/RAG-Enabled-blueviolet?style=flat-square" alt="RAG Enabled" />
  <img src="https://img.shields.io/badge/MCP-server-black?style=flat-square" alt="MCP Server" />
  <img src="https://img.shields.io/badge/local--only-no%20cloud-2b8a3e?style=flat-square" alt="Local Only" />
</p>

Context Forge is mainly a **context-creation** project, and mainly a **reverse-engineering** one. It installs a shared skill that turns an existing system — source repository or shipped artifact — into evidence-backed, technology-neutral specifications another team can rebuild **without the original code**.

> **The flow:** `init` installs the skill → `analyze` runs the agent → the agent uses `extract`/`search`/`pack` as evidence → writes `reconstruction/` specs → the analysis asks `questions` you answer → `rag` adds external knowledge → `ctxforge serve` exposes it all → `rewrite` plans an upgrade and hands the recreation to an AI in a fresh folder.

## Core Features

- **Reverse-engineering pattern (REA-aligned)**: every claim is labeled observed, inferred or unknown; a finding ledger and an index/wiring layer let an AI trace any statement to its evidence and never guess. It covers a source repository or a **shipped build with no source** — executables, libraries, installers and game archives — which routes to disassembly, metadata and runtime observation, including bringing an **Xbox Series title to PC** through a compatibility layer such as LarpCity.
- **Project Facts**: deterministic extraction of languages, frameworks, and manifests.
- **Source-less artifacts**: when only binaries are present, `extract` recognizes compiled executables and libraries, installers and packed game archives (and an Xbox Series `game_scarlett_master.exe`), reports a `binary-artifact` purpose, and routes the skill to the source-less procedure instead of failing.
- **Lexical Search**: model-less, local ranking of files by similarity.
- **Git-aware history**: reads commits with a bundled Go Git library (no external `git`, read-only) to record when files were created, changed or deleted, and boosts active files.
- **RAG System**: multi-modal (PDF, Image OCR) vector retrieval with role-based scoping.
- **Tracker Connectors**: Jira, Confluence, GitHub, GitLab and Trello, distinguishing epics and parent tickets from subtasks.
- **External skills & MCP servers**: Context Forge ships one skill and recommends the rest. `ctxforge skills list|inspect|suggest` detects when a project needs a source-less reverse (**REA**), a **Figma** design read, or live **Jira/Confluence/GitHub** access, and points you at the third-party skill or MCP server to install. It installs and runs none of them.
- **Subagents**: portable role contracts (researcher, documenter, coder, reviewer, operator) written as native files for the targets whose format is documented.
- **Automation host integrations**: importable n8n workflow templates; ctxforge stays the local compute step while the host owns triggers and delivery.
- **Tool-aware prompts**: `ctxforge prompt show --tool NAME` renders each CLI/IDE its own idiom, with history kept in the audit log.
- **Re-write to (upgrade-only)**: a four-column board (Evaluate → Todo → In Progress → Done) that plans a migration to an optimized stack (Rust, Go, sqlc, Svelte 5 + Vite, Cloudflare Workers/Pages, Tauri, Kotlin/Swift). It only offers upgrades over the stack you already use and never proposes a downgrade. You move a ticket Evaluate → Todo; the scheduler drives it through analysis → implement → verification → e2e → Done, recreating the project into a new folder. A front-end ticket gets a deterministic e2e stage with a screenshot list; a Done ticket is reopened into In Progress with a reason. It plans, and rewrites no code.
- **Use it from your own AI**: one HTTP server (`ctxforge serve`) serves the web UI, the human API, the machine Context API (`/v1`) **and MCP over HTTP (`/mcp`)** over the same knowledge store and the same SQLite connection. Clients that launch the process themselves still use `ctxforge mcp` (stdio).
- **One local config**: host and ports come from a gitignored `ctxforge.config.json` (`ctxforge.config.json.example` documents it) that the Go server and the Svelte tooling share; secrets and per-machine overrides come from a gitignored `ctxforge.env` (`ctxforge.env.example` documents it). The `ctxforge.` prefix means these never collide with a project's own `config.json` or `.env`. A clean checkout needs neither.
- **Agent Skills**: seamless integration with Claude, Copilot, Cursor, TRAE, and more.

## Getting Started

```sh
# Install the reverse-engineering skill
ctxforge init --agent trae

# Extract project context
ctxforge extract --output facts.json

# See which external skill or MCP server this project needs (REA, Figma, Atlassian, GitHub)
ctxforge skills suggest

# Plan a migration to a more optimized stack (upgrades only, no code rewritten)
ctxforge rewrite suggest

# Index external knowledge (docs, wikis, tickets) and query it
ctxforge rag upload --file design.pdf --scope "internal:admin"
ctxforge rag github --ref owner/repo#42
ctxforge rag query --text "architecture" --roles "admin"

# Build the distribution binary (compiles the Svelte UI + Go binary), then serve
make build        # -> build/ctxforge
ctxforge serve    # web UI + human API + Context API (/v1) + MCP (/mcp) on 127.0.0.1:7717

# For a client that launches the process itself, serve the store over stdio
ctxforge mcp      # MCP server (stdio)

# Point the host or ports somewhere else (optional, gitignored)
cp ctxforge.config.json.example ctxforge.config.json    # shared by the Go server and the Svelte tooling
cp ctxforge.env.example ctxforge.env                    # secrets + per-machine overrides

# Develop ctxforge itself: backend + live-reload UI (loopback-only)
make dev
# Or develop the UI against another project (it owns its own ctxforge.config.json)
make dev PROJECT=/path/to/app
```

`serve` runs one server for everything: the web UI, its JSON API, the machine
Context API (`/v1`) and **MCP over HTTP at `/mcp`**, all from one process over
one SQLite connection. It binds to `127.0.0.1` by default; to expose it on a
network address you provide a UI PIN and an API key. Neither secret is a flag —
the PIN is read from `CTXFORGE_PIN` (in `ctxforge.env`) or prompted for, hidden,
at startup, and the API key comes from `--key` or `CTXFORGE_API_KEY`; the browser
asks for the PIN to unlock the UI, and `/v1` and `/mcp` require the key as
`Authorization: Bearer <key>`. The `ctxforge` binary is the distribution
artifact; development lives in the Makefile — `make dev` runs the backend and a
live-reload UI together, `make build` compiles both from source, and `make
ctxforge ARGS="..."` runs the CLI from source.

### Configuration

Two optional, gitignored files hold everything that varies per machine;
committed templates document their shape. They are named with a `ctxforge.`
prefix so they never collide with a project's own `config.json` or `.env`, and
they live in the **project** you serve (the directory you pass to `ctxforge
serve` / `make dev PROJECT=...`).

| File | Holds | Shared by |
| --- | --- | --- |
| `ctxforge.config.json` | host, API port, Vite dev port, e2e port | `ctxforge serve`, `ctxforge mcp`, Vite, Playwright, `make dev` |
| `ctxforge.env` | Ollama URL, tracker tokens | every `ctxforge` command |

`ctxforge.config.json` is the one place the shared ports live, so the Go server
and the Svelte tooling cannot drift. `ctxforge.env` holds secrets and overrides;
a **real environment variable always wins** over a line in the file. Both files
are optional — a clean checkout and CI use the built-in defaults.

```sh
cp ctxforge.config.json.example ctxforge.config.json   # then edit host/port
cp ctxforge.env.example ctxforge.env                   # then add tokens
```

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

## Credits and showcase

Context Forge stands on the work of others, and two projects deserve explicit
thanks.

- **[REA — "Reverse Engineer Anything"](https://github.com/morluto/rea)**
  ([rea.tools](https://rea.tools), npm
  [`rea-agents`](https://www.npmjs.com/package/rea-agents)) is a companion skill
  and MCP server for **shipped artifacts with no source**: native binaries and
  libraries, managed .NET, mobile and Apple bundles, JavaScript/Electron and game
  archives, analyzed by disassembly, metadata and runtime observation. Context
  Forge adopts REA's evidence method — every claim labeled **observed**,
  **inferred** or **unknown** and traced through a finding ledger and an
  index/wiring layer (see
  [references/17-reverse-engineering-pattern.md](skills/ctxforge-analyze/references/17-reverse-engineering-pattern.md))
  — and, rather than reimplement it, recommends installing REA itself through
  `ctxforge skills suggest`. Context Forge vendors nothing from REA and does not
  require it for source-repository work. Thank you, REA.

- **[LarpCity](https://github.com/larpcity/larp)** (a modified **VIctory** build,
  GPL-3.0-or-later) is the compatibility layer that brings an **Xbox Series title
  to PC** by translating the console's runtime calls. Context Forge does not ship
  or replace it: when `extract` sees an Xbox Series build it records the LarpCity
  route and the layer as an external tool record, so the reconstruction documents
  stay honest about what is the title's own behavior and what the layer provides.
  Thank you, LarpCity.

Both repositories, in one place:
[github.com/morluto/rea](https://github.com/morluto/rea) and
[github.com/larpcity/larp](https://github.com/larpcity/larp).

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

`make dev` gives you a hot reload on **both** sides: the Go backend is rebuilt
and restarted by [air](https://github.com/air-verse/air) (see `.air.toml`)
whenever a `.go` file or an embedded skill document changes — the deferred-job
scheduler and the audit-log writer run inside that process, so they reload with
it — while Vite hot-reloads the Svelte UI and proxies `/api` and `/v1` to the
backend.

## Code quality, security & compliance

Every change must pass the same deterministic gate in CI (`.github/workflows/ci.yml`).
`make gate` runs all of it locally.

| Area | Go | Frontend (TypeScript) |
| --- | --- | --- |
| Formatting | `gofmt` + `gofumpt` + `goimports` | Prettier (`.prettierrc.json`) |
| Linting | `golangci-lint` (staticcheck, errcheck, unused, misspell) | ESLint flat config, type-aware |
| Types | `go vet` | `svelte-check` + `tsc` (strict) |
| Security (SAST) | `gosec` (built into golangci-lint) | `eslint-plugin-security` |
| Dependencies | `govulncheck` | `npm audit` in CI |
| Dead code | `deadcode` | `@typescript-eslint/no-unused-vars` |
| Unit tests | `go test ./...` | Vitest (jsdom) |
| End-to-end | — | Playwright (`make e2e`) |

Tool versions are pinned in the `Makefile` (`make tools`) and `web/package.json`,
so a clean checkout lints identically on every machine. The gate is
**fail-closed**: a finding is an error, never a warning.

See the "Known gaps" section in [HOWTO.md](HOWTO.md) for the current limits and
what is deliberately out of scope.
