# Integration registry and extension rules

The versioned registry is implemented in `internal/registry/registry.go`, reviewed 2026-12-12 against the official links recorded for each target. `ctxforge agents list` exposes the data, including documented capabilities, project and user skill roots, sources and limitations. "Documented" does not mean exercised against a particular installed version. Unknown minimum versions and unsupported features are reported rather than guessed.

## Targets and skill roots

| Target | Project | User | Launch |
| --- | --- | --- | --- |
| Claude Code | `.claude/skills` | `~/.claude/skills` | `claude` |
| Codex | `.agents/skills` | `~/.agents/skills` | `codex` |
| Copilot | `.github/skills` | `~/.copilot/skills` | `copilot -i` |
| Kiro | `.kiro/skills` | `~/.kiro/skills` | `kiro-cli chat` |
| Gemini CLI | `.gemini/skills` | `~/.gemini/skills` | manual |
| OpenCode | `.opencode/skills` | `~/.config/opencode/skills` | manual |
| Crush | `.crush/skills` | `~/.config/crush/skills` | manual |
| Qwen Code | `.qwen/skills` | `~/.qwen/skills` | manual |
| Amp | `.agents/skills` | `~/.agents/skills` | manual |
| Antigravity | `.agents/skills` | `~/.agents/skills` | manual |
| Zed | `.agents/skills` | `~/.agents/skills` | manual |
| Augment | `.augment/skills` | `~/.augment/skills` | manual |
| Cline | `.cline/skills` | `~/.cline/skills` | manual |
| Kilo Code | `.kilocode/skills` | `~/.kilocode/skills` | manual |
| Factory Droid | `.factory/skills` | `~/.factory/skills` | manual |
| Warp | `.warp/skills` | `~/.warp/skills` | manual |
| Devin CLI | `.devin/skills` | `~/.devin/skills` | manual |
| Cursor | `.cursor/skills` | `~/.cursor/skills` | manual |
| TRAE | `.trae/skills` | `~/.trae/skills` | manual |

Several targets read the shared `.agents/skills` path. Installing two of them writes the same files once; the second install reports the files as already present. Cursor has a CLI executable named `agent`, which is too generic to detect safely, so no launch is offered.

Each install copies the same embedded `skills/ctxforge-analyze/` bundle without generating always-on rules. The name stays `ctxforge-analyze` for compatibility. Scope `user` uses the home directory; there is no system scope. The manifest is an ownership record, not a tamper-proof signature. A file from `init` or a third party is never adopted as managed merely because its bytes match.

## Detection

Detection performs bounded filesystem metadata probes only. It reports an executable candidate separately from an existing configuration directory. Candidate names or paths can match unrelated executables and do not prove product identity, version, authentication, extension presence or skill support. The implementation does not inspect package databases, process lists, the Windows registry, Start Menu, desktop launchers or arbitrary app directories. Fixture tests cover different platform conventions but are not real macOS or Windows installation tests.

## Fact extraction

The skill tells the agent to start from `ctxforge extract` facts. That command and its package `internal/extract` are language-neutral: they read file names, small text files and dependency manifests only, so no client or platform needs language support. `search` and `pack` (`internal/similar`, `internal/pack`) add lexical ranking and bounded reading; they also read files only and never run code.

## Extending support

1. Add a documented target to the registry with verified skill roots, vendor, variants, official source URLs and explicit limitations.
2. Extend bounded detection in `internal/detection` only where executable names and locations have supporting evidence; keep IDE and standalone agent signals separate.
3. Add CLI launch behavior only if the product has a documented interactive interface and model or permission semantics. `internal/agent` owns the launch flags.
4. Add a framework rule to `internal/extract/frameworks.go` with its ecosystem, the platform kind it implies and a note about what it does not prove. Add a fixture test.
5. Never mark a capability implemented based on a file path alone. Validate on the real product and record the version.

Installation detects direct symlink components, but filesystem operations are not race-hardened and ancestor paths may contain user-controlled links. Only operate on trusted, stable directories. `agents update`, `agents repair` and `agents uninstall` are managed: they act only on files this tool created and nobody edited, tracked through the adjacent `.ctxforge-manifest.json`. Skills you wrote or edited are preserved and reported as conflicts. Settings and agent instructions are never touched.

## Subagents

Subagents are optional helper agents a main agent delegates to. Support is uneven across tools, so ctxforge never assumes a native format exists.

- The role set (researcher, documenter, coder, reviewer, operator) lives in the skill, not in ctxforge. Each role is a portable contract — a title, summary, instructions, a model tier and a capability set — written to `.ai-context/agents/roles.md` as plain Markdown any agent can read and adopt.
- Model tiers (`small`, `balanced`, `large`, `inherit`) abstract over each tool's own models. ctxforge does not invent model names: the tiers map to concrete names only for Claude (`haiku`/`sonnet`/`opus`), and every other target keeps the value it was given or leaves it blank.
- `ctxforge subagents install --agent TARGET` writes the config, the portable contract and, for a documented target, one native file per role. `subagents list` returns the roles and per-target support; `subagents inspect TARGET` reports whether a native format exists.
- Native files are written only for targets whose format is documented: Claude, Cursor, Copilot, Gemini, OpenCode, Factory and Kilo. Their frontmatter keys are the ones observed in each vendor's documentation; an explicit tool list is emitted only for Claude, where the tool names are verified. Every other target uses the portable contract directly and reports `native: false`.
- Role files are created only when absent, so hand-edits are preserved. The configuration file is the user's own and is replaced on re-run. User scope uses the home directory; a target with no documented user-scope directory rejects `--scope user`.

## n8n integrations

ctxforge stays the pure local compute step and remains a normal CLI. An automation host owns the parts a per-project CLI cannot: triggers, credentials and delivery. Shipping that logic inside Go would mean ctxforge becoming a daemon and a secret store, so it is deliberately left to the host.

`ctxforge integrations list|inspect|install` writes editable boilerplate to `.ai-context/integrations/n8n/`:

| Template | Trigger | Runs |
| --- | --- | --- |
| `search` | webhook POST `/ctxforge/search` | `ctxforge search --git --query ...` |
| `extract` | webhook POST `/ctxforge/extract` | `ctxforge extract` |
| `pack` | webhook POST `/ctxforge/pack` | `ctxforge pack --query ...` |
| `nightly-refresh` | schedule every 24 hours | `ctxforge search --git --query ...` |
| `rewrite` | schedule every 5 minutes | `ctxforge rewrite pickup` |

The `rewrite` template schedules the same ticket pipeline the in-process scheduler runs: it advances every ticket a user moved from Evaluate to Todo through analysis, implement and verification and — only for a front-end ticket — an e2e stage. ctxforge decides that deterministically and prints, per ticket, the stages that ran and the screenshot targets an e2e run must cover; the workflow summarises that and the runner captures the images. ctxforge captures nothing itself.

### The Integrations page: a toggle grid over an n8n catalog

The UI page at `/integrations` is **not** a tracker form and adds no connector of its own. It is a **toggle grid** over a curated, offline list of the n8n marketplace (`internal/integrations/catalog.go`), grouped by category. n8n owns the connector, its credentials and its triggers; ctxforge only records *which* n8n node the user wired up and the non-secret parameters its node needs. The running server never calls the marketplace.

Common services (Jira, Confluence, Trello, Google Drive, Notion, Asana, Postgres, MySQL, MongoDB, Dropbox) ship first-class with their own typed parameter forms. Every service is **disabled by default**; flipping its slider on an unconfigured service opens its parameter sheet, so a required field is filled before it can be on. A service with no fields to fill just enables.

ctxforge manages the plumbing for the user: the **workflow id is derived** (`ctxforge-<node>`), the instance id *is* the node id, and the **shared n8n base URL** is set once under Settings → *Automation (n8n)* (`n8nUrl`). The page therefore asks for neither. Parameters are the node's **typed fields** (text, url, number, password, select) — never free-form key/value rows.

Each node keeps **one** configuration, written as a project file at `.ai-context/integrations/n8n/registry.json` (mirroring the rewrite board's atomic tmp-then-rename write). Re-enabling or editing a service updates it in place; it is never duplicated. An instance captures:

| Field | Meaning |
| --- | --- |
| `id` | the node id — one configuration per node |
| `node` | the catalog node id (must be one of the catalog entries) |
| `workflowId` | generated by ctxforge from the node id (`ctxforge-<node>`) |
| `enabled` | whether the service is on (off by default) |
| `params` | the node's own named parameters (secrets are never echoed back) |
| `note` | an optional human note |

The endpoint surface is `GET/POST /api/integrations/n8n`, `POST /api/integrations/n8n/{id}/toggle` (flips `enabled` while keeping the stored parameters) and `DELETE /api/integrations/n8n/{id}`, all behind the same session/PIN protection as the rest of the UI; each mutation writes an `integration.n8n.add` / `integration.n8n.remove` audit event. ctxforge stores **no credentials** — they stay in n8n; the registry holds only the node, its workflow id and the non-secret parameters. The schema version is shared with the template set (`integrations.SchemaVersion`).

Every template runs only a documented ctxforge command through the host's command executor, which has shell access on that host — the install output says so. The templates are a starting point to import and review, not a managed integration. Files are created only when absent; an edited file is never overwritten. Other hosts (tracker and wiki connectors) can be added the same way.
