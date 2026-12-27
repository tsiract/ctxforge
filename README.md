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
  <a href="https://github.com/tsiract/ctxforge/stargazers"><img src="https://img.shields.io/github/stars/tsiract/ctxforge?style=flat-square&logo=github&label=stars" alt="GitHub stars" /></a>
  <a href="https://github.com/tsiract/ctxforge/network/members"><img src="https://img.shields.io/github/forks/tsiract/ctxforge?style=flat-square&logo=github&label=forks" alt="GitHub forks" /></a>
  <a href="https://github.com/tsiract/ctxforge/issues"><img src="https://img.shields.io/github/issues/tsiract/ctxforge?style=flat-square&logo=github&label=issues" alt="GitHub issues" /></a>
  <a href="https://github.com/tsiract/ctxforge/graphs/contributors"><img src="https://img.shields.io/github/contributors/tsiract/ctxforge?style=flat-square&logo=github&label=contributors" alt="GitHub contributors" /></a>
  <a href="https://github.com/tsiract/ctxforge/commits/main"><img src="https://img.shields.io/github/last-commit/tsiract/ctxforge?style=flat-square&logo=github&label=last%20commit" alt="Last commit" /></a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/focus-reverse--engineering-6f42c1?style=flat-square" alt="Reverse Engineering" />
  <img src="https://img.shields.io/badge/MCP-server-black?style=flat-square" alt="MCP Server" />
  <img src="https://img.shields.io/badge/local--only-no%20cloud-2b8a3e?style=flat-square" alt="Local Only" />
</p>

Context Forge is mainly a **context-creation** project, and mainly a **reverse-engineering** one. It installs a shared skill that turns an existing system — source repository or shipped artifact — into evidence-backed, technology-neutral specifications another team can rebuild **without the original code**.

> **The flow:** `init` installs the skill → `analyze` runs the agent → the agent uses `extract`/`search`/`pack` as evidence → writes `reconstruction/` specs → the analysis asks `questions` you answer → `rag` adds external knowledge → `ctxforge serve` exposes it all → `rewrite` plans an upgrade and hands the recreation to an AI in a fresh folder.

## What it does

- **Reverse-engineering pattern (REA-aligned).** Every claim is labeled observed, inferred or unknown, and traced through a finding ledger and an index/wiring layer. It covers a source repository or a **shipped build with no source** — executables, libraries, installers and game archives — including bringing an **Xbox Series title to PC** through a compatibility layer such as LarpCity. The reconstruction catalog is a floor, not a ceiling: a topic that outgrows one readable document keeps its top-level file as the stable entry point and splits into `product-overview/{N}-{title}.md`, and the web UI's **Progress & gaps** view (the `/progress` page) lists each expansion (a document's `children`) and counts the total, so a large project is never capped.
- **Deterministic facts.** `extract` reports languages, frameworks, manifests, platforms, declared routes and the declared database schema — tables with their columns, types, keys and constraints read from raw SQL DDL and Prisma models — plus source-less artifacts, without ever running project code; `search` and `pack` turn that into a bounded, citeable reading set.
- **Two packages: behavior spec and code model.** By default the analysis writes the **clean-room rebuild package** under `.ai-context/reconstruction/` — behavior only, no code and no implementation-derived pseudocode, so an independent team can rebuild without the source. When you want a self-sufficient model of the *code* — module dossiers, the call graph, design rationale, controlled pseudocode, front-end styling and motion — a second **deep-dive track** lands in `.ai-context/deep-dive/`. The two never mix.
- **A clarification loop, not a guess.** The analysis raises `questions` (kept in `.ai-context/questions/`) and the user answers them; an unresolved critical unknown blocks a readiness claim and is recorded as an explicit unknown rather than invented.
- **Hybrid code RAG with citations.** Index files, PDFs, images (plain OCR by default; local vision and cloud vision opt-in), Go symbols and Jira/Confluence/GitHub/GitLab/Trello tickets into one local store. Retrieval fuses dense vectors with lexical BM25 (Reciprocal Rank Fusion), is **role-scoped**, expands with surrounding context, and carries provenance on every hit. Vectors use an optional local **Qdrant**; SQLite stays authoritative, so a query still answers — visibly degraded — when Qdrant is down.
- **Pluggable embeddings with a daily ledger.** Embeddings run on a local **Ollama** by default; a single `"embedding"` block in `ctxforge.config.json` switches to **Cloudflare Workers AI**, **Google Gemini**, **Jina AI** or any **OpenAI-compatible** endpoint, and carries the "best" model to use per provider. Providers can be chained with a `first` or `round-robin` strategy, and `ctxforge rag usage` reports each provider's daily usage — read back from Cloudflare's analytics API where one exists, and from a local ledger everywhere else. Secrets stay in `ctxforge.env`; a hosted provider with no `CTXFORGE_EMBED_API_KEY` is skipped and retrieval falls through to the lexical (BM25) index, with a startup notice instead of a failure.
- **One server, three faces.** `ctxforge serve` serves the web UI (`/api` + SPA), the machine Context API (`/v1`) and **MCP over HTTP (`/mcp`)** from one process and one SQLite connection; `ctxforge mcp` serves the same MCP dispatcher over stdio for a client that launches the process itself.
- **A local web UI for the whole workflow.** The SPA mirrors the CLI: a **dashboard/progress** view, a **knowledge** view (text/PDF/image upload plus Jira/Confluence import), **integrations** sign-in, **model selection** (chat, embedding, vision/OCR), a **service inventory**, a tool-aware **prompt studio** and the **analyze** chat. Real URLs and the History API make every page bookmarkable with working back/forward.
- **Supporting work in the same CLI and UI.** Optional **subagents** (researcher, documenter, coder, reviewer, operator) as a portable contract; importable **n8n automation templates** the host triggers; read-only **git-aware history** (a bundled Go Git library, no external `git`); and **tool-aware prompts** that render each CLI/IDE its own idiom.
- **External skills, not more skills.** Context Forge ships one skill and recommends the rest. `ctxforge skills suggest` detects when a project needs a source-less reverse (**REA**), a **Rust port** (**Rust Anything**), a **Figma** read, live **Jira/Confluence/GitHub** access, or an editor bridge for a **Unity**, **Unreal**, **Godot** or **Qt** app, and points you at the third-party skill or MCP server to install. It installs and runs none of them.
- **Contribute findings back.** When an analysis turns up a pattern Context Forge did not know, the agent can generalize it and open a GitHub issue with `ctxforge share-skill`: a redacted digest read on stdin, never stored on the user's machine, and submitted only with `--submit` once `gh` is authenticated. A fail-closed check refuses any digest that still names the user's own environment.
- **Upgrade-only "re-write to" planner.** A four-column board (Evaluate → Todo → In Progress → Done) that only offers a migration to a more optimized stack and never a downgrade. It plans, and rewrites no code.
- **Service inventory drives the rewrite.** When the analysis finds a third-party service it lands in the project's `.ai-context/inventory/services.json` — the `/inventory` view. Any note or replacement you add there is part of the system: it is injected into the rewrite hand-off, so a decision like "we found Mailgun, but use AWS SES here" is honoured when a target is planned.
- **Same facts on every OS and client.** `extract` reports the same result on Windows, Linux and macOS (paths always `/`), and `ctxforge agents` installs the skill for nineteen AI clients — Claude Code, Codex, Copilot, Cursor, TRAE, Kiro, Gemini CLI and more — adapting path separators and detection folders per platform.
- **Safe by default.** `serve` binds to loopback with no auth; a non-loopback bind requires a UI PIN (never a flag) and an API key. Data leaves the machine only to services you configure, and a degraded path is always labelled degraded — never silently pretended healthy.

## Quick start

```sh
# Install the reverse-engineering skill into your project
ctxforge init --agent trae

# Extract deterministic facts, then see which external option the project needs
ctxforge extract --output facts.json
ctxforge skills suggest

# Plan a migration to a more optimized stack (upgrades only, no code rewritten)
ctxforge rewrite suggest

# Build the distribution binary, then serve everything from one process
make build        # -> build/ctxforge
ctxforge serve    # web UI + /api + Context API (/v1) + MCP (/mcp) on 127.0.0.1:7717
```

`ctxforge init` also writes a project's `ctxforge.config.json` (host and ports) and `ctxforge.env` (secrets and overrides) when they are missing, so both files are ready to edit. `serve` binds to `127.0.0.1` by default; to expose it on a network address you supply a UI PIN (read from `CTXFORGE_PIN` or prompted for, hidden) and an API key (`--key` or `CTXFORGE_API_KEY`).

Everything else — every command, every project shape, every AI client, the full configuration table and the known gaps — is in **[HOWTO.md](HOWTO.md)**. Integration rules are in [INTEGRATIONS.md](INTEGRATIONS.md).

## Contributors

<p align="center">
  <a href="https://github.com/tsiract/ctxforge/graphs/contributors">
    <img src="https://contrib.rocks/image?repo=tsiract/ctxforge" alt="Contributors" />
  </a>
</p>

<p align="center">
  <a href="https://star-history.com/#tsiract/ctxforge&Date">
    <img src="https://api.star-history.com/svg?repos=tsiract/ctxforge&type=Date" alt="Star history" width="600" />
  </a>
</p>

## Credits

Context Forge builds on the work of others.

**Reverse engineering and migration**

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
  require it for source-repository work.

- **[LarpCity](https://github.com/larpcity/larp)** (a modified **VIctory** build,
  GPL-3.0-or-later) is the compatibility layer that brings an **Xbox Series title
  to PC** by translating the console's runtime calls. Context Forge does not ship
  or replace it: when `extract` sees an Xbox Series build it records the LarpCity
  route and the layer as an external tool record, so the reconstruction documents
  stay honest about what is the title's own behavior and what the layer provides.

- **[Rust Anything](https://github.com/erkamyaman/rust-anything)**
  ([rustanything.ai](https://rustanything.ai/), crates.io and npm `rust-anything`)
  ports an app — or one hot function — to Rust piece by piece, recording how the
  original behaves and replaying the same inputs against the port. Context Forge
  recommends it through `ctxforge skills suggest` for a Rust migration and
  vendors none of it.

**Built with**

- [Ollama](https://github.com/ollama/ollama) and any project that speaks its
  HTTP API — the **local LLM** for embeddings, chat and vision, all on your
  machine.
- [Cloudflare Workers AI](https://developers.cloudflare.com/workers-ai/),
  [Google Gemini](https://ai.google.dev/) and [Jina AI](https://jina.ai/) — the
  optional **hosted embedding** providers, plus any OpenAI-compatible endpoint;
  a project stays local unless you select one.
- [Bubble Tea](https://github.com/charmbracelet/bubbletea) and
  [Lip Gloss](https://github.com/charmbracelet/lipgloss) — the animated intro
  banner on a bare `ctxforge`.
- [Qdrant](https://qdrant.tech/) (optional, self-hosted via
  [go-client](https://github.com/qdrant/go-client)) — the local vector index for
  hybrid retrieval. Keep SQLite as the authoritative store; no cloud vectors.
- [sqlc](https://github.com/sqlc-dev/sqlc) and
  [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) — type-safe SQL over
  pure-Go SQLite, no cgo.
- [go-git](https://github.com/go-git/go-git) — read-only Git history.
- [Svelte](https://github.com/sveltejs/svelte),
  [Vite](https://github.com/vitejs/vite) and
  [Tailwind CSS](https://github.com/tailwindlabs/tailwindcss) — the local web UI.
- [Tesseract](https://github.com/tesseract-ocr/tesseract) and
  [Poppler](https://gitlab.freedesktop.org/poppler/poppler) (`pdftotext`) — plain
  OCR and PDF text.
- [air](https://github.com/air-verse/air) — live reload for `make dev`.
- [n8n](https://github.com/n8n-io/n8n) — the optional automation host for the
  bundled templates.

## Development

```sh
make install # detect and install the missing toolchain (Go, Node via nvm, Tesseract, optional Docker)
make tools   # install the pinned quality-gate tools
make check   # static analysis + Go tests + frontend unit tests
make gate    # full quality gate: lint, dead code, vulnerabilities, tests
make dev     # run the backend + live-reload UI together
make build   # compile the Svelte UI + the distribution binary
```

`make install` bootstraps a fresh machine or clean checkout: it installs only
what is missing (git/make/curl, Go, Node.js + npm via nvm, Tesseract for plain
OCR, and optionally Docker for a local Qdrant), then runs `make tools` and
`npm install`. See
[HOWTO.md](HOWTO.md#install) for the details.

`make dev` gives you a hot reload on **both** sides: the Go backend is rebuilt and
restarted by [air](https://github.com/air-verse/air) (see `.air.toml`) whenever a
`.go` file or an embedded skill document changes, while Vite hot-reloads the
Svelte UI and proxies `/api` and `/v1` to the backend. The test suite has three
tiers: Go unit/functional tests (`go test ./...`), Vitest unit tests for the
Svelte UI (`make web-test`), and Playwright end-to-end tests (`make e2e`).

The code-quality and security gate, and the "Known gaps" section, are documented
in [HOWTO.md](HOWTO.md).
