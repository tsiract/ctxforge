# How to use Context Forge

This guide shows what Context Forge does for different project types, operating systems and AI clients. It uses the current implementation. Where a step is not implemented, it says so.

## What Context Forge is

Context Forge has two parts.

1. **The `ctxforge` command.** It installs a skill, launches an AI client, and extracts facts from a project.
2. **The `ctxforge-analyze` skill.** It tells the AI client how to investigate a project and write documents that let another team rebuild the system without the source code.

The skill works for any language and platform. It has one entry file, twenty-two references and thirty-one workflows. One shape workflow matches each detected platform. Use `unfamiliar-codebase-orientation` when nobody on the team knows the code.

Context Forge ships **one** skill (this one). For reverse-engineering a source-less artifact, porting an app to Rust, reading a Figma design, reading a live Jira, Confluence or GitHub project, inspecting a running Unity, Unreal, Godot or Qt app, finding duplicated and dead code, or building a legible admin or dashboard UI, it recommends a **third-party skill or MCP server** you install and authorize, rather than reimplementing it. `ctxforge skills` lists those options and detects which fit your project.

## Install

The binary is a single file. It needs no runtime.

| System | Build | Put on PATH |
| --- | --- | --- |
| Windows | `make release` (or `go build -o build/ctxforge.exe ./cmd/ctxforge`) | Add `build\` to `PATH` |
| Linux | `make release` | `cp build/ctxforge ~/.local/bin/` |
| macOS | `make release` | `cp build/ctxforge /usr/local/bin/` |

`make release` cross-compiles Windows, Linux and macOS binaries for amd64 and arm64. It does not sign or publish them.

### Prepare a machine to build from source

`make install` prepares a fresh machine (or a clean checkout) for building and running Context Forge. It detects what is already installed and installs only what is missing, then finishes the last mile so the workflow runs immediately:

| Tool | Why | Installed how |
| --- | --- | --- |
| `git`, `make`, `curl` | the build workflow itself | the system package manager (on macOS, the Xcode command line tools) |
| Go | builds `ctxforge` and the pinned `make tools` tools | Homebrew on macOS; the official tarball on Linux (a distro Go can be older than the pinned toolchain) |
| Node.js + npm | builds the Svelte UI | `nvm`, installing the LTS release |
| Tesseract | the default `plain` image → text OCR | the system package manager |
| Docker + Compose | optional; only needed for a local Qdrant | the official installer on Linux, Docker Desktop on macOS |

```sh
make install
```

It is idempotent: anything already on `PATH` is left untouched, and a tool it did not install is never upgraded or removed. Docker is the only optional step — if it cannot be installed the script carries on, because the default retrieval path uses SQLite. When Go and npm are present it also runs `make tools` and `npm ci`, so `make check`, `make build` and `make dev` work right away. The Makefile resolves the Go tools by absolute path from `GOBIN` and adds `GOBIN` and, for an `nvm` Node, `~/.nvm` to `PATH`, so the gates run even before you reopen the terminal. It never runs the project's code; it only prepares the toolchain.

Then, in the project folder:

```sh
ctxforge init --agent trae
ctxforge analyze --agent claude --yes
```

## The commands the AI uses

The skill tells the AI to start with facts from the tool. This is what the AI runs and what it gets.

| Command | Result |
| --- | --- |
| `ctxforge version` | Version string, for citation |
| `ctxforge extract --output .ai-context/evidence/facts.json` | JSON facts: platforms, languages, manifests, dependency groups, declared routes and tables, topics, documents, config files |
| `ctxforge extract --tag laravel` | Same facts; exit code 1 and `No evidence for tag "laravel"` when absent |
| `ctxforge extract --max-files 5000` | Bounded scan for very large trees; `totals.truncated` says the result is partial |
| `ctxforge extract --format text` | A short human summary of the same facts: purpose, languages, platforms, counts |
| `ctxforge extract --diff .ai-context/evidence/facts.json` | What changed since that facts file was written; JSON by default, `--format text` for a short report |
| `ctxforge search --query "refund" --limit 20` | Files ranked by word similarity to the query; a lead, not a finding |
| `ctxforge search --query "refund" --no-cache` | Same result, no cache file written |
| `ctxforge pack --budget 200000 --output FILE` | One reading document with selected files and the files left out |
| `ctxforge pack --query "booking" --budget 80000` | The same, ranked toward one topic |
| `ctxforge inventory --output .ai-context/evidence/inventory.json` | Every file with SHA-256 |
| `ctxforge validate --inventory FILE` | Exit 0 when the tree is unchanged, 1 when it changed |
| `ctxforge symbols` | Go declarations only; a location hint, never a behavior claim |
| `ctxforge agents detect` | Offline evidence of installed AI clients |
| `ctxforge skill export --output ctxforge-analyze.zip` | The skill as a ZIP with a checksum |
| `ctxforge skills list` | The external skills and MCP servers Context Forge recommends (REA, Rust Anything, Figma, Atlassian, GitHub, Unity, Unreal, Godot, Qt, Fallow, jscpd, Dashboard Design, Build Admin Panel) as JSON |
| `ctxforge skills inspect rea` | One option's purpose, install step, endpoint, documentation and limitations |
| `ctxforge skills suggest` | Which external option fits this project, with the evidence that recommended it |

`extract` reads file names, small text files, dependency manifests and a bounded set of source files for declared endpoint patterns and pinned versions. It never compiles or executes project code. It gives the same facts on Windows, Linux and macOS; paths always use `/`.

Three fields answer "what is this project?" without reading code:

- `purpose` gives one label with a confidence and its reasons. Example: `cli-tool`, because `package.json` declares a `bin` entry. It is a hypothesis; test it.
- `frameworks` lists declared frameworks and toolchains per ecosystem, with the manifest path. Example: `django` from `requirements.txt`, `spring-boot` from `pom.xml`, `efcore` from a `.csproj`.
- `languages` counts files per extension label.

### The clarification loop and the two document packages

The analysis is not a one-shot document generator; it has a feedback loop and two
output tracks.

- **Questions.** Where the evidence cannot settle a behavior, the analysis raises
  a question instead of guessing. The list lives under `.ai-context/questions/`
  and is managed with `ctxforge questions list | add | answer`; a critical
  unresolved unknown blocks a readiness claim and is recorded as an explicit
  unknown, never invented. The `clarification-interview` workflow is the
  structured form of that loop.
- **Clean-room rebuild package.** The default output under
  `.ai-context/reconstruction/` is behavior only — no source code, no
  implementation-derived pseudocode — so another team can rebuild the system
  without seeing the original.
- **Deep-dive code model.** When you want a self-sufficient model of the *code*
  (module dossiers, the application call graph, design rationale, controlled
  pseudocode, front-end styling and motion), the `code-structure-deep-dive`
  workflow writes a second package under `.ai-context/deep-dive/`. The two
  packages are kept separate and never mixed into the same hand-off.

## RAG, the Context API, MCP and the local web UI

`extract`, `search` and `pack` read the repository. The other face of the tool
indexes outside knowledge — files, PDFs, images, Jira/Confluence and issue
trackers — into a local knowledge store and serves it back with citations.

### RAG: upload and query

```sh
ctxforge rag upload --file design.pdf --scope "internal:admin"
ctxforge rag upload --file diagram.png --type image --ollama http://127.0.0.1:11434
ctxforge rag query --text "how to deploy" --roles "admin,ops"
ctxforge rag sync                                              # migrate existing SQLite embeddings into Qdrant
```

Retrieval is always role-scoped: an empty scope role list means public. Each hit
returns `DocumentID`, `source`, `type`, `metadata` and `Score` so it can be
cited. Plain image→text OCR is the default; the local vision model and the
paid cloud provider are opt-in.

Retrieval is **hybrid**: a dense vector ranking and a chunk-level lexical BM25
ranking are fused with Reciprocal Rank Fusion, then filtered by scope,
deduplicated and expanded with neighbouring chunks (bounded by a context
budget). Exact identifier matches get a deterministic nudge so a symbol lookup
such as `DeleteDocument` beats a fuzzy one. No LLM runs during retrieval.

### Embedding providers, models and daily usage

Embeddings do not have to stay local. Every backend plugs into one embedding
interface, so switching is a config change, not a rebuild. Five providers ship:

| Provider | `provider` | Default "best" model | Endpoint | Daily usage |
| --- | --- | --- | --- | --- |
| Local Ollama | `ollama` (default) | `nomic-embed-text` | `http://localhost:11434` | local, uncapped |
| Cloudflare Workers AI | `cloudflare` | `@cf/baai/bge-base-en-v1.5` | `https://api.cloudflare.com/client/v4` | **queryable** (GraphQL analytics) |
| Google Gemini | `gemini` | `text-embedding-004` | `https://generativelanguage.googleapis.com` | local ledger |
| Jina AI | `jina` | `jina-embeddings-v3` | `https://api.jina.ai` | local ledger |
| OpenAI-compatible | `openai` | `text-embedding-3-small` | `https://api.openai.com` | local ledger |

The **`"embedding"`** block in `ctxforge.config.json` holds the non-secret
selection — the primary provider, an optional model override, the per-provider
"best" model map, the `first`/`round-robin` strategy, an optional provider chain
and per-provider daily caps. `ctxforge init` scaffolds it:

```json
{
  "embedding": {
    "provider": "ollama",
    "model": "",
    "strategy": "first",
    "fallback": [],
    "models": {
      "ollama": "nomic-embed-text",
      "cloudflare": "@cf/baai/bge-base-en-v1.5",
      "gemini": "text-embedding-004",
      "jina": "jina-embeddings-v3",
      "openai": "text-embedding-3-small"
    },
    "dailyLimit": {}
  }
}
```

- `provider` — the primary backend. `model` overrides its model (empty uses
  `models[provider]`, then the built-in default). `models` is the "best model to
  use" per provider, so the config carries one explicit choice each.
- `fallback` — further providers, in priority order, tried when the primary
  fails or is over budget. Every provider in a chain must produce the **same
  model and dimension**, because the vectors share one collection.
- `strategy` — **`first`** (the default) always starts at the primary and only
  moves on when it fails or hits its cap; **`round-robin`** rotates the starting
  provider across calls to spread the load.
- `dailyLimit` — a per-provider request cap per UTC day so the router steers
  around a spent free tier. An omitted or zero entry means no local cap.

**Secrets never live in the config file.** The API key and the Cloudflare
account id come from `ctxforge.env` (or the real environment, which wins):
`CTXFORGE_EMBED_API_KEY` (with `GEMINI_API_KEY`/`GOOGLE_API_KEY`,
`CLOUDFLARE_API_TOKEN`, `JINA_API_KEY`, `OPENAI_API_KEY` accepted as
provider-specific fallbacks), `CTXFORGE_EMBED_PROVIDER`, `CTXFORGE_EMBED_MODEL`,
`CTXFORGE_EMBED_BASE_URL`, `CTXFORGE_EMBED_STRATEGY` and
`CTXFORGE_CF_ACCOUNT_ID` (Cloudflare only).

**What the embed API key is — and why setting it is best.**
`CTXFORGE_EMBED_API_KEY` is the credential ctxforge sends to a *hosted* provider
(Cloudflare, Gemini, Jina or an OpenAI-compatible endpoint) to turn text into
vectors. Those vectors are what the dense index searches, so the key is what
turns on **semantic** retrieval. It is optional: with no key ctxforge runs fully
local, and when no provider in the chain can serve — the key is missing, or every
provider is capped or offline — queries still answer, but from the **lexical
BM25** ranking instead (keyword, not semantic), and ctxforge says so rather than
failing. A hosted provider with no key is simply skipped, and `ctxforge serve`
and `ctxforge mcp` print a one-line notice at startup when the primary provider
has none. To get the best results, set the key; it is a secret, so it lives in
`ctxforge.env`, never in `ctxforge.config.json`.

**Daily usage.** Only Cloudflare Workers AI exposes a usage API, so it is read
back server-side via the GraphQL Analytics API (`aiInferenceAdaptiveGroups`,
`sum.totalNeurons`; the free allocation is 10,000 neurons/day per account,
resetting at 00:00 UTC). That query needs a token with **Account Analytics:
Read** in addition to Workers AI: Read. Gemini and Jina publish no usage API, so
their per-day usage is measured from a **local ledger** that counts ctxforge's
own calls in the same SQLite store. `rag usage` reports both, per provider:

```sh
ctxforge rag usage                      # today
ctxforge rag usage --days 7             # the last week
ctxforge rag usage --day 2026-01-31     # one day
ctxforge rag usage --json               # machine-readable
```

### Vector index: Qdrant (optional)

Dense vectors live in a local **Qdrant** instance when it is enabled; the
authoritative documents, chunks, metadata, scope and provenance always stay in
SQLite, and Qdrant payloads hold only the identifiers and the fields needed to
filter. Enable it in `ctxforge.config.json`:

```json
{
  "qdrant": { "enabled": true, "host": "127.0.0.1", "port": 6334, "tls": false }
}
```

```sh
make qdrant-up     # start Qdrant via docker-compose (persistent storage under .qdrant/, gitignored)
make qdrant-down   # stop it
ctxforge rag sync  # migrate existing SQLite embeddings into Qdrant without regenerating them
```

`rag sync` is resumable and idempotent: it reads the existing embedding BLOBs,
validates their dimension against the collection, keeps the same chunk
identities (deterministic point IDs), and upserts without re-embedding. It never
silently skips a record — failures are reported and retried on the next run.
SQLite embeddings are kept during the migration and rollback period.

Every collection is keyed by embedding model, dimension and index version
(`ctxforge_<model>_<dim>_v<version>`), so changing the model or dimension opens a
separate collection instead of mixing incompatible vectors. When Qdrant is not
reachable, `serve` answers from SQLite and records a `vector.unavailable`
degraded event rather than pretending retrieval succeeded.

### Tracker connectors

```sh
ctxforge rag jira --key PROJ-123 --scope "engineering:dev"   # JIRA_BASE_URL, JIRA_EMAIL, JIRA_TOKEN
ctxforge rag confluence --id 456789                          # CONFLUENCE_BASE_URL, CONFLUENCE_EMAIL, CONFLUENCE_TOKEN
ctxforge rag github --ref owner/repo#42                      # GITHUB_TOKEN for private repos
ctxforge rag gitlab --ref group/project#7                    # GITLAB_TOKEN for private repos
ctxforge rag trello --card 5abbe4b7ddc1b351ef961414          # TRELLO_KEY and TRELLO_TOKEN
```

Every ticket is stored with normalized metadata (`provider`, `key`, `kind`,
`state`, `url`, `parent`, `epic`, `project`, `labels`, `children`) and one
provider-neutral kind in `metadata.kind`:

- `epic` — a container of work.
- `parent` — an issue with children (sub-issues, subtasks, child cards).
- `subtask` — belongs to a parent; `metadata.parent` and `metadata.epic` point upward.
- `task` — a standalone work item.

Jira uses `issuetype` and `parent`; GitHub uses issue types, the `epic` label,
`parent_issue_url` and sub-issue counts; GitLab uses `type` and `epic.iid`;
Trello uses labels, an `[EPIC]`/`EPIC:` title marker or a `Parent:` line. Use the
kind to place each ticket at the right level when you rebuild.

### One server: build and serve

The web UI + human API (`/api`), the machine Context API (`/v1`) and MCP over
HTTP (`/mcp`) are one server, run by `serve`, over one knowledge store and one
SQLite connection. Development — building and a live-reload UI — lives in the
Makefile, not in the `ctxforge` binary.

```sh
make build                                       # compile the UI + Go binary into build/ctxforge
ctxforge serve                                   # one server: UI + /api + /v1 + /mcp on 127.0.0.1:7717
ctxforge serve --host 0.0.0.0 --key K            # network bind: prompts for the UI PIN (hidden), needs the API key
ctxforge mcp                                     # MCP over stdio, for a client that launches the process
ctxforge mcp --api http://127.0.0.1:7717
```

`make build` compiles the Svelte UI and the Go binary that embeds it, so `serve`
starts fast with no Node toolchain. Context API endpoints under `/v1`:
`GET /v1/health`, `GET /v1`, `GET /v1/documents`, `GET /v1/documents/{id}`,
`GET /v1/tickets`, `POST /v1/search`, `POST /v1/index`. When a key is set, send
it as `Authorization: Bearer <KEY>` or `X-API-Key: <KEY>`; `/v1/health` stays
open. `serve` also answers **MCP over HTTP** at `POST /mcp` (the Streamable HTTP
transport), sharing the store and the same bearer key, so an AI client can dial
`http://127.0.0.1:7717/mcp` instead of launching `ctxforge mcp`. The MCP server
exposes tools `search_context`, `list_documents`, `get_document`,
`ticket_index` and `context_api`.

### Local web UI development (`make dev`)

`make dev` is development only: it runs the same server as `serve` and
additionally starts the Vite dev server, so the UI reloads live while `/api`
and `/v1` are served by the Go process. Ctrl+C stops both. It never sends data
to a third-party cloud. The `ctxforge` binary is the distribution artifact and
carries no `dev`/`build` commands; those are Makefile targets.

By default `make dev` points the backend at the ctxforge repository itself.
Pass `PROJECT=` to develop the UI against another project instead; that project
owns its own `ctxforge.config.json`, so the port travels with it.

```sh
make dev                                  # backend + live-reload UI for ctxforge (loopback only)
make dev PROJECT=/path/to/app             # develop the UI against another project
CTXFORGE_API_PORT=8080 make dev           # use another backend port for one run
make ctxforge ARGS="serve --port 8080"    # run the CLI from source, like the binary
```

If a run was interrupted and left a port busy, `make kill` reclaims it: it stops
whatever listens on the served project's API, Vite and e2e ports. It is
deliberately narrow — it never stops Docker and never touches the Qdrant
container, so Docker's port forwarders and the vector database keep running
(stopping Qdrant is `make qdrant-down`, its own command). `make dev` runs
`make kill` first, so a fresh `make dev` always starts clean.

```sh
make kill                                 # reclaim ctxforge's own dev ports
make kill PROJECT=/path/to/app            # reclaim another project's dev ports
```

### One local config: `ctxforge.config.json` and `ctxforge.env`

The host and the ports live in one gitignored file, `ctxforge.config.json`,
read by both the Go server and the Svelte tooling (Vite and Playwright) so they
cannot drift apart. Secrets and per-machine overrides — the local LLM URL and
tracker tokens — live in a gitignored `ctxforge.env`. The `ctxforge.` prefix
keeps both from colliding with a project's own `config.json` or `.env`. Both
files belong to the **project you serve**: the directory you pass to `ctxforge
serve`, or the one `make dev PROJECT=...` targets. Both are optional (a clean
checkout and CI use the built-in defaults), and **`ctxforge init` writes both
into the project when they are missing**, so there is nothing to copy by hand —
a file that already exists is left untouched. A **real environment variable
always wins** over a line in `ctxforge.env`.

`ctxforge.config.json` holds the shared shape — `{"host","port","webPort","e2ePort"}`
(host `127.0.0.1`, port `7717`, web `5173`, e2e `7718`), plus two optional
blocks a fresh scaffold leaves at their off/neutral defaults:

- `"qdrant"` — `{"enabled":false,"host":"127.0.0.1","port":6334,"tls":false}`.
  Turn it on to index vectors in a local Qdrant; leave it off to stay on SQLite.
- `"retrieval"` — the hybrid knobs (`topK`, `denseLimit`, `lexicalLimit`,
  `denseWeight`, `lexicalWeight`, `rrfK`, `expand`, `neighborRadius`,
  `contextBudget`). Omitted fields keep their built-in defaults.

`ctxforge.env` starts as a commented template — `OLLAMA_URL` (the local LLM
URL), the JIRA_/CONFLUENCE_/GITHUB_/GITLAB_/TRELLO_ tokens, a `QDRANT_API_KEY`
for an authenticated Qdrant, plus a commented `CTXFORGE_PIN` and
`CTXFORGE_API_KEY` you can uncomment to bypass the serve prompt.

| Flag | Default | Purpose |
| --- | --- | --- |
| `--host` | `ctxforge.config.json` `host` (`127.0.0.1`) | Bind address. Non-loopback requires a UI PIN and `--key`. |
| `--port` | `ctxforge.config.json` `port` (`7717`) | HTTP port. |
| `--key` | `$CTXFORGE_API_KEY` | Machine API bearer key for `/v1` and `/mcp`. Required for network binds. |
| `--ollama` | `$OLLAMA_URL` or `http://localhost:11434` | Local LLM endpoint (an Ollama-compatible HTTP API) for embeddings, chat and OCR. |
| `--store` | `<root>/.ai-context/ctxforge.db` | SQLite knowledge store path. |

The non-loopback UI PIN is deliberately **not** a flag: a flag would leak through
the process list (`ps`) and shell history. Set `CTXFORGE_PIN` in `ctxforge.env` to
skip the prompt, or run interactively and type it when asked (the input is
hidden).

The UI covers a dashboard/progress view, a knowledge view (text, PDF and image
upload plus Jira/Confluence import), integrations sign-in, model selection (chat,
embedding, vision/OCR), a **service inventory**, the tool-aware prompt studio and
the analyze chat. It is unauthenticated on loopback only; bound to a network
address, the UI requires a session unlocked with the PIN, and `/v1` and `/mcp`
require `--key`. URLs use the History API, so every page is bookmarkable and
browser back/forward works.

## Subagents, automation, history and prompts

Beyond the analysis commands, `ctxforge` mirrors the CLI and the UI for the
supporting work. All of it is local and none of it runs project code.

- **Subagents** are optional helper agents a main agent delegates to. The roles
  (researcher, documenter, coder, reviewer, operator) live in the skill as a
  portable contract written to `.ai-context/agents/roles.md`; native files are
  written only for the targets whose format is documented. Model tiers
  (`small`, `balanced`, `large`, `inherit`) map to the tool's own models.
- **Automation host integrations** are importable n8n workflow templates; the
  host owns triggers and delivery while `ctxforge` stays the local compute step.
  `integrations install` writes editable templates to
  `.ai-context/integrations/n8n/` that are never overwritten once edited.
- **Git-aware history** reads commits with a bundled Go Git library (no external
  `git`, read-only) to record when files were created, changed or deleted, and
  to boost active files.
- **Tool-aware prompts** render each CLI/IDE its own idiom
  (`ctxforge prompt show --tool NAME`); the prompt history is the audit log.

```sh
ctxforge subagents list                          # roles and per-target support
ctxforge subagents install --agent claude --main-model sonnet --set coder=haiku
ctxforge integrations list                       # n8n workflow templates
ctxforge integrations install --name search,pack
ctxforge history --format json                   # git-aware file history
ctxforge prompt show --tool claude               # tool-aware analysis prompt
```

See [integration design and limitations](INTEGRATIONS.md) for the registry rules
and the extension guide.

## What it does: a project nobody on the team knows

This is the migration case. The work starts with orientation, not documents.

**Command order.**
1. `ctxforge extract` and read `purpose`, `frameworks`, `platforms`, `documents`.
2. `ctxforge search --query "<words the users use>"` for each capability, entity, message and error text.
3. `ctxforge pack --budget 200000 --output .ai-context/evidence/context-pack.md` for a bounded first read.
4. Read the fixed order in `workflows/unfamiliar-codebase-orientation.md`: boundary, entrances, one full path, state, rules, time and failure, operations.
5. Write `product-overview.md` first, then the rest of the catalogue.

The catalogue fixes the top-level entry points, not the ceiling. A topic that
outgrows one readable document keeps its top-level file as the stable entry point
and splits into a sibling folder of numbered sub-documents —
`product-overview.md` → `product-overview/{N}-{title}.md` — so no knowledge is
crammed into a fixed set of files. The web UI's **Progress & gaps** view (the
`/progress` page) lists each expansion (a document's `children`) and counts the
total.

When the analysis finds a third-party service it is recorded in the project's
service inventory (`.ai-context/inventory/services.json`, the `/inventory` view).
Add a note or a replacement there and it becomes part of the system: it is
injected into the rewrite hand-off, so a decision such as "we found Mailgun, but
use AWS SES here" is honoured when a target is planned.

`pack` puts the files that match `--query` first, then fills the budget with manifests, entry points and shallow files. Every selected file shows its reason, and every file left out is listed.

**Limit.** `search` matches words and identifiers, not meaning. A relevant file with different words ranks low. The cache at `.ai-context/cache/similar.json` is disposable and holds no source text beyond term counts, paths, sizes and hashes.

## What it does: a Laravel web application

**Detected.** `artisan` gives `laravel` with high confidence. `composer.json` gives `php-composer`. `docker-compose.yml` gives `container`. Dependencies show `require: laravel/framework, php` and `scripts: test, serve`.

**Workflow.** `laravel-and-php-apps`.

**AI steps.**
1. Run `ctxforge extract --tag laravel --tag php`.
2. List routes, controllers, models, migrations, jobs, scheduled tasks and views.
3. Write `functional-capabilities.md` as domain capabilities: "a signed-in member submits a booking request; the system validates the dates, reserves a slot, sends a confirmation".
4. Write `api-contracts.md` for each reachable URL, `data-contracts.md` from migrations, `authorization-model.md` from policies and middleware.
5. Write `external-services.md` for database, mail, storage, queue, payment and cache. Each gets a responsibility and a technology record.
6. Write `failure-behavior.md` for validation errors, failed jobs, mail rejection and database timeouts.
7. Write `acceptance-criteria.md` as Given/When/Then scenarios that run without the PHP source.

**Not done by the tool.** The tool does not run `php artisan route:list` and does not read source syntax. The AI reads the files, unless the user permits running the framework.

## What it does: an iOS app and a game

### iOS app

**Detected.** `App.xcodeproj/project.pbxproj` and `App/Info.plist` give `ios` with high confidence. `Package.swift` adds `swift-package`.

**Workflow.** `mobile-apps`.

**AI steps.** Map every screen and its navigation. Record each permission request and what happens on denial. Record local storage, offline behavior, sync, token refresh and sign-out cleanup. Record push notifications and deep links. Record store rules for any purchase. Write `failure-behavior.md` for lost network, expired session, denied permission and crashed sync.

**Not done by the tool.** The tool does not build the app, run the simulator or read SwiftUI code.

### Game

**Detected.** `project.godot` gives `godot` with kind `game`. `ProjectSettings/ProjectVersion.txt` or a `*.unity` scene gives `unity`. A `*.uproject` or `*.uplugin` gives `unreal`. An entry executable named `game_scarlett_master.exe` gives `xbox-series` with kind `game`. A game folder with scenes and assets but no engine marker gives no `game` kind; the AI must confirm the engine from documentation.

**Workflow.** `game-projects`.

**AI steps.** Write game states and transitions, rules for win and loss, score and progression, input behavior, save format and versioning, and the authority model for online play. For Unity, record the engine version and whether the shipped build is Mono or IL2CPP. For Unreal, record the engine association, the module list and where assets live. For an Xbox Series build run through a D3D12 compatibility layer such as LarpCity, record the layer and its version and the save container, and take gameplay rules from observation, never from the disassembly. Acceptance scenarios must cover one full session from start to failure.

**Not done by the tool.** The tool does not open scenes, run the engine or measure frame rate.

## What it does: a Tauri app

**Detected.** `tauri.conf.json` gives `tauri` with high confidence, plus `desktop-app`. The web half appears as `javascript-package`. Cargo and Vite or Next markers appear when present.

**Workflow.** `desktop-apps`.

**AI steps.** Write both halves. List every command the UI sends to the native side, with input, output and error. List every permission and the check that enforces it. Record file system reach, update source, signature check and rollback. Record per-platform differences for Windows, macOS and Linux.

**Not done by the tool.** The tool does not run the app or test a signed update.

## What it does: a Qt or .NET desktop app

**Detected.** A `.pro`/`.pri` file or a `.qrc` resource gives `qt` with kind `desktop-app`. A `.csproj` or `.fsproj` gives `dotnet`, plus a declared framework when present (`wpf`, `winforms`, `maui`, `aspnet`). A `.sln` lists the projects.

**Workflow.** `desktop-apps`.

**AI steps.** For Qt, read the qmake project or the CMake target that calls `find_package(Qt…)`, the `.qrc` resources, the `.ui` forms and the `qml/` modules; record which target ships and how each screen behaves. For .NET, read the solution and each project's `TargetFramework` and `PackageReference`; a managed assembly gives type, method and resource metadata, not runtime behavior. Record local files, settings, migrations and update behavior either way.

**Not done by the tool.** The tool does not run the app, resolve the full dependency graph or read a decompiled method body.

## What it does: a binary with no source (games reverse, Xbox to PC)

When a desktop or server app, or a game, arrives as a **shipped build with no
source** — a vendor drop, or a console title you bring to PC — there is nothing to
read as code. The skill still applies: the rebuild comes from disassembly,
metadata and runtime observation.

**Detected.** `extract` records only the artifact names and reports the
`binary-artifact` purpose. A lone executable or library (`.exe`, `.dll`, `.so`,
`.dylib`, `.wasm`) gives `native-binary`; an installer or bundle (`.msi`, `.dmg`,
`.appx`, `.apk`) gives `binary-package`; a packed game archive (`.rpf`, `.pak`,
`.uasset`, `.umap`) gives `game-archive`; an Xbox Series entry executable named
`game_scarlett_master.exe` gives `xbox-series` (kind `game`). `extract` does not
read the bytes — the name is a routing hint, not observed behavior.

**Workflow.** `game-projects` for a game, `desktop-apps` for an application, plus
`references/17-reverse-engineering-pattern.md` for the source-less procedure.

**AI steps.**
1. Confirm which artifact is the entry point. Unpack an installer to a bounded
   member inventory; disassemble or inspect metadata of an executable.
2. Cite offsets and SHA-256 for static facts; get behavior from runtime
   observation the user approves. Never present a static reading as behavior.
3. Write the same document set — capabilities, rules, state, contracts, failure
   behavior — marking each claim observed / inferred / unknown.

**LarpCity (Xbox Series to PC).** An Xbox Series title comes as an unpacked game
folder holding `game_scarlett_master.exe`, the `.rpf` archives (`appdata0.rpf`,
`common.rpf`, `levels.rpf`, …) and `data\ttdb\graphics\ttdb_graphics.ttpf`.
**LarpCity** (`github.com/larpcity/larp`, a modified **VIctory** build) is a
**D3D12 compatibility layer**, not an emulator: it answers the title's OS and
runtime calls and translates D3D12, shaders, audio and input to PC equivalents,
running your own files natively on Windows or Linux/Proton. Record the layer and
its version (for example `v1.2.4`) as an external tool, note that it ships no
game files, and record the save container under `data\7952987A\` (`saves\` and
`storage\`, default `%LOCALAPPDATA%\larp\data\7952987A\`) for save migration.
LarpCity is distinct from the other forks (`larp-amd`, `VIda-LARP`,
`larp-amd-linux`, `Darner`, and CNF's original larp).

**Not done by the tool.** `ctxforge` never runs or reads the artifact. Disassembly,
unpacking and runtime observation need external tools the user approves. The
`bin\` and `obj\` folders are skipped, so a build output nested there is not
scanned. Run `ctxforge skills suggest` to see the recommended external option
(REA) for this case when it is detected; see *What it does: external skills*.

## What it does: a Node.js or Bun backend, an AWS Lambda function

**Detected.** `package.json` gives `javascript-package` and the `node` language. A declared server framework (`express`, `fastify`, `koa`, `hono`, `@nestjs/core`) gives `nodejs-backend`. `bun.lock`, `bun.lockb` or `bunfig.toml` gives `bun-project`. `@aws-sdk/client-lambda` or `aws-sdk` gives `aws-lambda`. `aws-cdk-lib` gives `aws-cdk`. `serverless.yml`, `sam.yaml` or `template.yaml` gives `serverless`. `cdk.json` or `sst.config.ts` gives `infrastructure-as-code`.

**Workflow.** `nodejs-bun-and-serverless`.

**AI steps.**
1. Run `ctxforge extract --tag node --tag lambda --tag bun`.
2. Read the manifest: package manager, runtime, start scripts, framework.
3. List every route, handler, event source and scheduled job with its input, output and error shape.
4. For a function: record the timeout, memory, retry count, batch size, duplicate risk, cold start and execution role scope.
5. Write `api-contracts.md`, `business-rules.md`, `data-contracts.md`, `deployment-architecture.md` and `failure-behavior.md`.
6. Write `acceptance-criteria.md` for one accepted call, one rejected call, one timeout and one repeated delivery.

**Not done by the tool.** The tool does not import, run or deploy the code. A declared library is intent; the AI must find where it is used.

**Limit.** A monorepo has several deployable units. The tool reports one platform entry per marker, not one per workspace. The AI must split the units by reading the workspace files.

## What it does: a React, Svelte or Vue front end

**Detected.** `react`, `svelte`, `vue`, `solid-js`, `@angular/core` or a framework config file gives the framework and `front-end`. A `.tsx` or `.jsx` file gives `react` with low confidence; a `.svelte` file gives `svelte`; a `.vue` file gives `vue`. `next.config.js`, `svelte.config.js`, `nuxt.config.ts` and `angular.json` give a high-confidence framework marker.

**Workflow.** `web-front-ends`.

**AI steps.** List every route and screen: who may open it, and what it shows while loading, when empty and when it fails. Record form rules, duplicate-submit protection, client state ownership, shared links, the API calls and the error text. Record what the server checks again. Record what an open tab does when you deploy a new version.

**Not done by the tool.** The tool does not render the app. The AI reads the components and the route table.

## What it does: design, tracker and wiki tools (Figma, Jira, Trello, Confluence)

These tools are **not** repository folders. The tool has no way to read them, and it never tries. Binary design files are not copied.

**Detected.** A design file (`.fig`, `.sketch`), a tracker or wiki configuration (`confluence.yml`, `figma.config.json`), or a client library such as `figma-api` gives an entry in `external_tools_evidence`, and a `design-and-product-sources` topic.

**Workflow.** `design-trackers-and-knowledge-tools`.

**AI steps.**
1. Ask the user before any external access. Use an exported file or a connected app if the user allows one.
2. Build a source register: kind, name, owner, last update, status.
3. Record the screen and flow inventory from the design, the intent and acceptance wording from the tracker, and the documented contracts from the wiki.
4. Label all of it **documented**, never **observed**.
5. Keep every contradiction between a source and the code, and list it as an open question.

**What it gives you.** The skill does not *find* a Figma file by itself. It tells the AI where to look, what each source can prove, and how to record it so another team can use it. A tracker and a wiki give intent and wording. Only the code gives observed behavior.

## What it does: external skills (REA, Rust Anything, Figma, Atlassian, GitHub, engines, duplicate detection, dashboard UI)

Context Forge ships **one** skill. For a capability that is not context creation
— reading a source-less artifact, porting an app to Rust, a Figma design, a
live Jira, Confluence or GitHub project, inspecting a running Unity, Unreal,
Godot or Qt app, finding duplicated and dead code, or building a legible admin
or dashboard UI — it points the AI at a
**third-party skill or MCP server** you install and authorize, instead of adding
another Context Forge command. That keeps Context Forge small and lets you swap
an option without waiting for it to catch up.

**The catalog.** `ctxforge skills list` prints thirteen recommended options:

| Id | Option | Kind | Recommended when |
| --- | --- | --- | --- |
| `rea` | REA — Reverse Engineer Anything | skill + MCP | a source-less artifact must be read (binary, library, installer, managed PE, APK/IPA, JS/ASAR bundle, game archive) |
| `rust-anything` | Rust Anything | skill + MCP | an app must be ported to Rust piece by piece, checked against the original |
| `figma` | Figma MCP server | MCP | a Figma design is the source of a user interface |
| `atlassian` | Atlassian MCP server | MCP | a live Jira, Confluence or Bitbucket project is in scope |
| `github` | GitHub MCP server | MCP | live GitHub issues, pull requests or code search are needed |
| `unity` | MCP for Unity | MCP | a **Unity** project must be inspected or exercised in the editor |
| `unreal` | Unreal MCP (Epic Games) | MCP | an **Unreal Engine** project must be inspected or driven in the editor |
| `godot` | Godot MCP | MCP | a **Godot** project must be run or inspected |
| `qt` | Sonde (Qt application MCP) | skill + MCP | a running **Qt** application must be inspected |
| `fallow` | Fallow | skill + MCP | a **TypeScript or JavaScript** project must be read for duplicated or dead code, import cycles, complexity or weak tests |
| `jscpd` | jscpd | skill + MCP | duplicated or near-duplicate code must be found in a project of any of **224 languages** (the general fallback when Fallow's JS/TS scope does not fit) |
| `dashboard-design` | Dashboard Design | skill | a **front-end** admin, analytics or ops screen must be designed or critiqued so it reads at a glance; respects the project's own design system |
| `build-admin-panel` | Build Admin Panel | skill | a back-office admin panel, dashboard, backoffice or CMS must be built or scoped for an existing app, researched against its real backend and verified in a browser |

**AI steps.**
1. Run `ctxforge skills suggest`. It runs `extract`, matches the facts against
   each option's triggers and prints the matches with the evidence that
   recommended them (for example `binary-artifact` → `rea`).
2. Read `ctxforge skills inspect ID` for the exact install step, endpoint,
   documentation and limitations.
3. Recommend the option, then **stop**. Installing and authorizing it is your
   decision; Context Forge installs nothing and sends no data.
4. After you install it, the AI uses the option's own tools and records which
   version it used and what the result does and does not prove.

**Not done by the tool.** `ctxforge skills` is a catalog and a detector only. It
does not install, update or run any third-party skill or MCP server, and a
matched signal does not prove an option is installed or that it will work. The
option's own documentation is the only source for its capabilities, limits and
vendor terms.

## Can it handle these?

| Project | Does the skill cover it? | How |
| --- | --- | --- |
| Any language backend | Yes | `technology-neutral-rebuild` and `references/15` |
| Node.js, Bun, Lambda, serverless | Yes | `nodejs-bun-and-serverless`, plus markers in `extract` |
| React, Svelte, Vue, Angular | Yes | `web-front-ends`, plus markers in `extract` |
| Mobile and desktop apps, games | Yes | `mobile-apps`, `desktop-apps`, `game-projects` |
| Qt and .NET desktop apps | Yes | `desktop-apps`; `extract` reports the `qt` and `dotnet` markers |
| Unity and Unreal games | Yes | `game-projects`; `extract` reports the `unity` and `unreal` markers |
| A shipped binary with no source | Yes | `extract` reports the `binary-artifact` purpose; the source-less route is in `references/17` |
| An Xbox Series title brought to PC (LarpCity) | Yes | `game-projects`; `extract` reports `xbox-series`; the layer is recorded as an external tool |
| Figma, Jira, Trello, Confluence | Partly | `design-trackers-and-knowledge-tools`; the AI needs access that you give it |
| A project nobody on the team knows | Yes | `unfamiliar-codebase-orientation`, plus `search` and `pack` |
| A project with no code, only documents | Yes | `onboarding` and `clarification-interview`; all claims stay documented |

For any shape, the answer to "will it rebuild my project?" is the same: the skill gives the procedure and the required documents. The quality still depends on the evidence you let the AI read.

## What it does: another system kind

| Project | Marker | Workflow |
| --- | --- | --- |
| Service or daemon | service build and unit file | `application-topology` with `references/04-interfaces-and-integrations.md` |
| Kernel or driver | `Kconfig`, module build | `references/12-rebuild-blueprint.md` kernel section |
| Data pipeline | job and scheduler configuration | `cicd-and-deployment` with `functional-reverse-engineering` |
| Unknown | no clear marker | `onboarding`, then `scope-management` |

## What changes with the operating system

| Step | Windows | Linux | macOS |
| --- | --- | --- | --- |
| Install binary | copy `ctxforge.exe`, add folder to `PATH` | copy to a `PATH` folder, `chmod +x` | copy to a `PATH` folder, `chmod +x` |
| Skill install | `.claude\skills\ctxforge-analyze\SKILL.md` | same, with `/` | same, with `/` |
| Agent detection | PATH, known install folders and Start Menu shortcuts; the Windows registry is **not** read | PATH and known IDE folders | PATH, `/Applications` entries for known clients |
| File paths in facts | reported with `/` | `/` | `/` |
| Permissions | no special step | no special step | macOS may ask for folder access; grant the project folder only |
| Hard links and symlinks | symlinks recorded, never followed | same | same |

The tool gives the same facts on all three systems. Detection of installed AI clients is weaker on Windows because the Windows registry is not read; on every system an executable candidate is evidence, not proof of version, sign-in or skill support.

## What changes with the AI client

| Client | Install | Launch | What to type |
| --- | --- | --- | --- |
| Claude Code | `ctxforge init --agent claude` | `ctxforge analyze --agent claude` | `/ctxforge-analyze` |
| OpenAI Codex | `--agent codex` | `ctxforge analyze --agent codex` | skill selector or `$ctxforge-analyze` |
| GitHub Copilot | `--agent copilot` | `ctxforge analyze --agent copilot` | ask it to use `ctxforge-analyze` |
| Cursor | `--agent cursor` | open the IDE; no launch | ask the chat to use `ctxforge-analyze` |
| TRAE | `--agent trae` | open the IDE; no launch | open the skill and ask it to run |
| Kiro | `--agent kiro` | `ctxforge analyze --agent kiro` | `/ctxforge-analyze` |
| Gemini CLI | `--agent gemini` | open the CLI; no launch | ask it to use `ctxforge-analyze` |
| OpenCode, Crush, Qwen Code, Cline, Kilo, Augment, Factory, Warp, Devin | `--agent <id>` | open the CLI; no launch | ask it to use `ctxforge-analyze` |
| Amp, Antigravity, Zed | `--agent <id>` | open the client; no launch | ask it to use `ctxforge-analyze` |

`ctxforge agents list` prints all nineteen targets with their documented skill path. Only Claude, Codex, Copilot and Kiro have a supported launch in this version. For the others, the tool installs the skill and you open the chat yourself. Automatic chat injection is not implemented. Skill discovery depends on the client version.

## Example: TRAE on Windows, Laravel project

1. Open the Laravel folder in TRAE.
2. In a terminal, run `ctxforge init --agent trae`. This writes `.trae\skills\ctxforge-analyze\` with all fifty-four files.
3. Run `ctxforge extract --tag laravel` to confirm the detection.
4. Open the TRAE skill list, select `ctxforge-analyze`, and ask it to produce the rebuild package.
5. Approve the `.ai-context/` output folder when TRAE asks.
6. Review `external-services.md` and `acceptance-criteria.md` first. They show the most gaps.

## Example: Claude Code on macOS, iOS app and game

1. In the project folder, run `ctxforge init --agent claude`.
2. Run `ctxforge extract --tag mobile-app --tag game`.
3. Run `ctxforge analyze --agent claude --model YOUR_MODEL --effort high`.
4. Confirm the launch prompt. Claude reads the platform workflow that the facts point to.
5. Check the coverage ledger: every screen, every permission and every game state must be listed or marked not investigated.

## Example: Kiro on Linux, Tauri app

1. Run `ctxforge init --agent kiro`.
2. Run `ctxforge extract --tag desktop-app --tag tauri`.
3. Run `ctxforge analyze --agent kiro`.
4. Choose reasoning effort in Kiro's `/model` menu if needed.
5. Read `api-contracts.md`; it lists the UI-to-native commands. Confirm each command has a documented permission and check.

## Code quality, security and compliance

Every change must pass the same deterministic gate in CI
(`.github/workflows/ci.yml`); `make gate` runs all of it locally. Tool versions
are pinned in the `Makefile` (`make tools`) and `web/package.json`, so a clean
checkout lints identically on every machine. The gate is **fail-closed**: a
finding is an error, never a warning.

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

## Known gaps

These are real limits of this version. Nothing here is hidden: the tool reports
what it did not do, and the skill labels every unknown as unknown. Items that
are deliberately out of scope carry **(out of scope)** and a reason, so a
missing feature is never mistaken for a bug.

**Fact extraction**

- `extract` reads file names, manifests, pinned versions and a bounded set of source files for declared endpoint and schema patterns. It does not parse full source syntax or build a call graph, so a route is text evidence and does not prove the route is mounted or reachable. For raw SQL DDL and Prisma models it also reads the declared table columns, types, keys and constraints from the statement text — but it never connects to a database, so a table, column or constraint is a declaration that may not match what is deployed.
- Platform and framework detection uses markers and declared dependencies. An uncommon framework can be missed, and a declared framework is intent, not proof that the code uses it.
- Search and pack are lexical: they match words, identifiers and paths, not meaning. A relevant file that uses different words ranks low.
- There is no model-based semantic search. The concept lexicon only covers curated synonyms; real semantic matching needs a model, a download or an API, which this tool deliberately avoids **(out of scope)**.
- Design, tracker and wiki tools (Figma, Jira, Trello, Confluence) are recorded as reference files only. `extract` does not read their content; the skill tells the agent to use an export or a connected app that you allow **(out of scope)**.
- Compiled and packaged artifacts (executables, libraries, installers, game archives) are recorded by file name only; `extract` does not read their bytes, so an artifact id (`native-binary`, `binary-package`, `game-archive`, `xbox-series`) is a routing hint for disassembly or extraction, not observed behavior. A folder with only artifacts reports the `binary-artifact` purpose. Build outputs under `bin\` and `obj\` are skipped, so nested binaries are not counted.

**AI client integration**

- Only Claude, Codex, Copilot and Kiro have a supported launch. Every other target is installed but you open the chat yourself; automatic prompt injection is not implemented.
- Launch flags for the remaining clients are added only after the installed version is checked, so today they report that no launch is supported **(out of scope until a version is confirmed)**.
- Installation and skill invocation are not verified against a real version of every registered target, including skill-discovery refresh and precedence **(out of scope; needs each product installed)**.
- Native rules, commands and hooks are not generated. Only the portable agent and subagent files are written; native files are added only where the format and version are confirmed **(out of scope per target)**.
- Client detection is offline and partial: it reads PATH, known install folders and Start Menu shortcuts, never the Windows registry. An executable candidate is evidence, not proof of version, sign-in or skill support. The Windows registry and editor-extension relationships are not inspected.
- There is no recorded example session per client; this guide describes the procedure, not a verified run against each product **(out of scope)**.

**Distribution**

- `make release` cross-compiles but does not sign, notarize or publish binaries, and there is no cross-platform installer. Signed release automation is out of scope.
- No update channel is implemented for the binary or the skill bundle.

**Validation**

- Filesystem writes are not hardened against hostile concurrent changes.
- No independent team has been asked to rebuild a sampled capability from the generated documents alone; that end-to-end check is not part of this repository **(out of scope)**.
- The "re-write to" planner does not yet give per-target effort estimates or an ordered task breakdown.
- No license has been selected. Ask the owner before adding one.

A documented gap narrows what you can claim, never what the tool hides. Every
item above is reported in the facts, in the command help, or in the skill.

## Next steps

1. Run `ctxforge init` in one project per client you use.
2. Run `ctxforge extract` and compare the result with what you know about the project.
3. Run one full analysis and review the produced documents for missing behavior.

For the integration registry rules and the extension guide, see
[INTEGRATIONS.md](INTEGRATIONS.md).
