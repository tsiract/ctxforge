# Context Forge HOWTO

Detailed usage and examples for `ctxforge`.

## Setup and Installation

Build from source with Go 1.23+:

```sh
make check
make build
# Move build/ctxforge to your PATH
```

## AI Agent Integration

`init` installs the `ctxforge-analyze` skill in your project.

```sh
# Select your agent
ctxforge init --agent trae
ctxforge init --agent cursor
ctxforge init --agent claude
```

Supported agents: Claude Code, OpenAI Codex, GitHub Copilot, Cursor, TRAE, Kiro, Gemini CLI, and more.

## Project Analysis

### Facts Extraction
`extract` reports language-neutral project facts as JSON.

```sh
ctxforge extract --output .ai-context/evidence/facts.json
ctxforge extract --tag laravel,php
```

### Lexical Search
`search` ranks files by lexical similarity.

```sh
ctxforge search --query "booking confirmation email" --limit 20
```

### Context Packing
`pack` writes a bounded context document.

```sh
ctxforge pack --query "workflow routing" --budget 80000 --output context.md
```

## RAG (Retrieval-Augmented Generation)

Context Forge supports advanced RAG with vector search, multi-modal extraction, and secure scoping.

### Uploading Documents
Supports text, PDF, and images (OCR via Ollama).

```sh
ctxforge rag upload --file design.pdf --scope "internal:admin"
ctxforge rag upload --file diagram.png --type image --ollama http://localhost:11434
```

### External Connectors
Fetch and index data from Jira, Confluence, GitHub, GitLab and Trello. Each
record is stored with normalized metadata (`provider`, `key`, `kind`, `state`,
`url`, `parent`, `epic`, `project`, `labels`, `children`).

```sh
# Requires JIRA_BASE_URL, JIRA_EMAIL, JIRA_TOKEN env vars
ctxforge rag jira --key PROJ-123 --scope "engineering:dev"

# Requires CONFLUENCE_BASE_URL, CONFLUENCE_EMAIL, CONFLUENCE_TOKEN env vars
ctxforge rag confluence --id 456789

# GitHub / GitLab issues (set GITHUB_TOKEN / GITLAB_TOKEN for private repos)
ctxforge rag github --ref owner/repo#42
ctxforge rag gitlab --ref group/project#7

# Trello card (set TRELLO_KEY and TRELLO_TOKEN)
ctxforge rag trello --card 5abbe4b7ddc1b351ef961414
```

### Ticket Hierarchy
Trackers model work differently, so the connectors classify every ticket into
one provider-neutral kind stored in `metadata.kind`:

- `epic` — a container of work.
- `parent` — an issue with children (sub-issues, subtasks, child cards).
- `subtask` — belongs to a parent; `metadata.parent` and `metadata.epic` point upward.
- `task` — a standalone work item.

Jira uses `issuetype` and `parent`; GitHub uses issue types, the `epic` label,
`parent_issue_url` and sub-issue counts; GitLab uses `type` and `epic.iid`;
Trello uses labels, an `[EPIC]`/`EPIC:` title marker or a `Parent:` description
line. Use the kind to place each ticket at the right level when you rebuild.

### Secure Querying
Enforces role-based access control on vector retrieval. Hits return
`DocumentID`, `source`, `type`, `metadata` and `Score` for evidence citation.

```sh
ctxforge rag query --text "how to deploy" --roles "admin,ops"
```

## External API and MCP Server

`ctxforge` is not only a one-off analysis tool. The local knowledge store can be
served to another AI so it can retrieve project context on demand.

```sh
# HTTP Context API (defaults to 127.0.0.1:7718). A non-loopback host needs --key.
ctxforge serve
ctxforge serve --host 0.0.0.0 --key "choose-a-secret"

# MCP server over stdio, for registering in your AI client
ctxforge mcp
ctxforge mcp --api http://127.0.0.1:7718
```

Context API endpoints under `/v1`: `GET /v1/health`, `GET /v1` (describe),
`GET /v1/documents`, `GET /v1/documents/{id}`, `GET /v1/tickets`,
`POST /v1/search`, `POST /v1/index`. When a key is set, send it as
`Authorization: Bearer <KEY>` or `X-API-Key: <KEY>`; `/v1/health` stays open.

The MCP server exposes tools `search_context`, `list_documents`,
`get_document`, `ticket_index` and `context_api`, and tells the connected AI how
to call the Context API for more context — including the base URL and endpoints.


## Local Web UI (`ctxforge dev`)

`dev` starts a small local web UI (Svelte 5 + Tailwind, SQLite-backed) for
managing knowledge, connectors, models and prompts through the browser. It is a
local-only tool: it never sends data to a third-party cloud.

```sh
# Loopback only (default). No authentication.
ctxforge dev

# Custom port or project directory
ctxforge dev --port 8080 /path/to/project

# Expose on the network: a temporary PIN is REQUIRED and asked for in the UI
ctxforge dev --host 0.0.0.0 --pin "choose-a-temp-password"

# Point at a non-default Ollama endpoint
ctxforge dev --ollama http://127.0.0.1:11434
```

| Flag | Default | Purpose |
| --- | --- | --- |
| `--host` | `127.0.0.1` | Bind address. Non-loopback requires `--pin`. |
| `--port` | `7717` | HTTP port. |
| `--pin` | _(empty)_ | Temporary password. Ignored on loopback; required for network binds. |
| `--ollama` | `http://localhost:11434` | Ollama endpoint for embeddings, chat and OCR. |
| `--store` | `<root>/.ai-context/ctxforge.db` | SQLite knowledge store path. |

What the UI covers:

- **Dashboard / Progress** — status of every reconstruction document and the gaps.
- **Knowledge** — upload text, PDF and images, plus Jira/Confluence import.
- **Integrations** — sign in to Jira and Confluence from the browser.
- **Models** — pick chat, embedding and vision (OCR) models, then run an analysis.
- **Prompt** — edit the generalized, tool-agnostic analysis prompt used by agents.

Security model: the server is unauthenticated on loopback only. When bound to a
network address, every API route requires a session unlocked with the `--pin`
value; the UI asks for it once and stores a session cookie. URLs use the History
API, so every page is bookmarkable and the browser back/forward buttons work.

## Supported Locations

| Agent | Project skill location |
| --- | --- |
| Claude Code | `.claude/skills/ctxforge-analyze/SKILL.md` |
| GitHub Copilot | `.github/skills/ctxforge-analyze/SKILL.md` |
| Cursor | `.cursor/skills/ctxforge-analyze/SKILL.md` |
| TRAE | `.trae/skills/ctxforge-analyze/SKILL.md` |

For more details, see the [integration design](docs/integrations.md).
