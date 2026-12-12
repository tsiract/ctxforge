# Context Forge

Context Forge installs a shared codebase-investigation skill into your project, gives the agent deterministic project facts, and launches a supported AI coding agent to use them. The skill is maintained in this repository and embedded in the standalone binary; installation does not download anything or require a development runtime. The skill guides an agent to reconstruct a legacy system as a language-independent, code-free behavioral blueprint for an independent implementation team, with a separate evidence trail. This is an early implementation, not a finished reconstruction platform.

See [HOWTO.md](HOWTO.md) for what Context Forge does with a Laravel app, an iOS app and game, or a Tauri app, on Windows, Linux or macOS, with Claude, Codex, Copilot, Cursor, TRAE or Kiro.

## Quick start

Build from source with Go 1.23 or later:

```sh
make check
make build
cd /path/to/your/project
/path/to/ctxforge/build/ctxforge init
/path/to/ctxforge/build/ctxforge extract --tag laravel
/path/to/ctxforge/build/ctxforge search --query "booking confirmation"
/path/to/ctxforge/build/ctxforge analyze
```

`make build` writes `build/ctxforge` (`build\ctxforge.exe` on Windows). It is one static file with no runtime dependency; copy it to a folder on `PATH`. The same commands work on Windows, Linux and macOS.

`init` asks which agent to configure and installs the bundled `ctxforge-analyze` skill in the current directory. Use `ctxforge init --agent claude` (or `codex`, `copilot`, `cursor`, `trae`, `kiro`) to select directly. A different project directory may be passed as the final argument. The bundled skill includes fifteen investigation references and 27 workflow Markdown files; all are installed and verified alongside `SKILL.md`. Existing identical bundles are left alone; modified or conflicting files are never overwritten. Re-running a newer binary with a different bundled skill will report a conflict rather than update it automatically.

`analyze` detects supported agent executables on `PATH`, asks which one to launch, asks for a model and, where supported by this launcher, reasoning effort, and requests consent before starting an interactive session with an initial instruction to use the installed skill. Leave model or effort blank to use the agent's settings. Available models depend on the agent, account and version; Context Forge does not invent a model list. For Copilot and Kiro, select effort in the agent's `/model` menu. For Cursor or TRAE, open the project in the IDE and ask its chat to use `ctxforge-analyze`; automatic TRAE chat injection is not implemented.

```sh
ctxforge init --agent codex
ctxforge analyze --agent codex --model YOUR_MODEL --effort high
# Explicit noninteractive confirmation; omit model/effort to use agent defaults:
ctxforge analyze --agent claude --yes
```

`--yes` is explicit consent to launch the agent, including possible network use and source transmission. The agent may read files, contact its provider, and execute tools or edit files depending on its own permissions and configuration. Review those settings, project trust, data policies, and costs. Context Forge does not bypass agent permissions, verify the agent's claims, guarantee that the agent loads the skill, or guarantee the agent will follow its instructions. The launcher checks that the installed skill matches the bundled one before launching. The skill asks the agent to preserve existing files, seek approval for risky operations, and distinguish evidence from inference; these are instructions to the agent, not a security sandbox.

### Supported project skill locations

| Agent | Project skill location | Launch |
| --- | --- | --- |
| Claude Code | `.claude/skills/ctxforge-analyze/SKILL.md` | `claude` interactive initial prompt |
| OpenAI Codex | `.agents/skills/ctxforge-analyze/SKILL.md` | `codex` interactive initial prompt |
| GitHub Copilot | `.github/skills/ctxforge-analyze/SKILL.md` | `copilot -i` |
| Cursor | `.cursor/skills/ctxforge-analyze/SKILL.md` | IDE chat, manual |
| TRAE | `.trae/skills/ctxforge-analyze/SKILL.md` | IDE chat, manual |
| Kiro | `.kiro/skills/ctxforge-analyze/SKILL.md` | `kiro-cli chat` |
| Gemini CLI | `.gemini/skills/ctxforge-analyze/SKILL.md` | chat, manual |
| OpenCode | `.opencode/skills/ctxforge-analyze/SKILL.md` | chat, manual |
| Crush, Qwen Code, Cline, Kilo Code, Augment, Factory Droid, Warp, Devin | `.<vendor>/skills/ctxforge-analyze/SKILL.md` | chat, manual |
| Amp, Antigravity, Zed | `.agents/skills/ctxforge-analyze/SKILL.md` | chat, manual |

Nineteen documented targets are in the registry, and `ctxforge agents list` prints every path with its limitations. Discovery of installed clients is limited to the four CLI executables that Context Forge can safely identify; it does not detect every installed IDE, tool, model, or account. CLI flags and skill discovery depend on the installed agent version. If a launch fails, check the agent's own help and authentication. On supported clients, invoke `/ctxforge-analyze` in chat if needed; Codex uses its skill selector or `$ctxforge-analyze`. The initial prompt requests use of the skill but is not a guarantee of explicit slash-command dispatch.

Agent conventions were checked against [Claude Code](https://code.claude.com/docs/en/skills), [Codex](https://developers.openai.com/codex/skills), [Copilot](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-skills), [TRAE](https://docs.trae.ai/ide/skills), and [Kiro](https://kiro.dev/docs/skills/). Their formats and flags may evolve.

## Project facts for the agent

The skill tells the agent to start with `ctxforge` facts instead of guessing.

```sh
ctxforge extract                       # JSON facts for the current directory
ctxforge extract --output .ai-context/evidence/facts.json
ctxforge extract --max-files 5000      # bounded scan of a very large tree
ctxforge extract --tag laravel,php     # exit 1 when a tag has no evidence
```

`extract` works the same way for every language and platform. It reads file names, small text files and dependency manifests only; it never parses, compiles or executes project code. The output contains:

- `purpose`: one orientation label with a confidence and the reasons for it. Kinds are `web-application`, `mobile-app`, `desktop-app`, `game`, `system`, `cli-tool`, `library`, `library-or-service`, `monorepo`, `infrastructure`, `multi-platform`, `documentation-only` and `unknown`. It is an inference, not a fact.
- `platforms`: detected shapes with `id`, `kind` (`web-application`, `mobile-app`, `desktop-app`, `game`, `system`, `deployment`, `library-or-service`), `confidence`, `evidence` paths and `notes` about what the evidence does not prove.
- `frameworks`: declared frameworks, libraries and toolchains per ecosystem (`node`, `python`, `ruby`, `php`, `go`, `rust`, `jvm`, `dotnet`, `dart`, `swift`), each with the manifest path and a note about what the declaration does not prove.
- `languages`: file counts per extension label.
- `manifests` and `dependencies`: recognised build and package manifests with their declared dependency groups.
- `topics`: file-name signals such as routes, migrations, tests or infrastructure, with example paths.
- `documents` and `config_files`: candidate reading lists.
- `external_tools_evidence`: reference files for design, tracker and wiki tools, such as a design file or a tracker configuration. Their content is not read; the skill uses them as a pointer and asks before any external access.
- `totals`: file count, bytes and whether the scan was truncated.
- `classification`, `root` and `limitations`: the observation label, the scanned root and the stated limits.

Exit codes are 0 for success, 1 for a scan error or a missing `--tag` match, and 2 for invalid usage. Output files are created exclusively; the parent directory must already exist. `--tag` missing is a normal result, printed as `No evidence for tag "NAME"`. A facts file is evidence of the files, not proof of runtime behavior, deployment or completeness.

### Find code and pack a context

```sh
ctxforge search --query "booking confirmation email" --limit 20
ctxforge search --query "refund" --no-cache          # write nothing
ctxforge pack --budget 200000 --output .ai-context/evidence/context-pack.md
ctxforge pack --query "workflow routing" --budget 80000
```

`search` builds a small local index and ranks files by lexical similarity to the query. It uses signed feature hashing over TF-IDF weighted tokens: standard library only, no model, no network, no cgo. The index is one cache file at `.ai-context/cache/similar.json`. A second run reuses the terms of every file whose size and modification time did not change, so only edited files are read again. The cache holds paths, sizes, hashes and term counts; delete it at any time. Similarity is lexical: it finds shared words and identifiers, not meaning. Report a hit as a lead.

`pack` writes one Markdown document with a bounded set of files, a reason per file and the list of files that did not fit the budget. Without `--query` it prefers documentation, manifests, entry points and shallow files. With `--query`, matching files come first and structure fills the rest of the budget. Both commands skip dependency, build and cache directories, and neither runs project code.

## Reconstruction skill

The entry point is [`SKILL.md`](skills/ctxforge-analyze/SKILL.md). Its fifteen references and 27 workflows cover evidence and scoping, capabilities and workflows, domain and data lifecycle, interfaces and integrations, security and operations, developer clarification and legacy deviations, clean-room blueprint and readiness gates, and large-repository continuity. They also define how to write each document, how to turn implementation into a technology-neutral capability, how to document third-party services without depending on the vendor, how to structure a rebuild package as if the source code will be deleted, how to use the CLI facts, and how the same procedure applies to any language. Eight shape workflows cover Laravel and PHP apps, Node.js/Bun/serverless backends, browser front ends (React, Svelte, Vue), mobile apps, desktop apps, games, and design/tracker/wiki sources; other system kinds use the blueprint reference. `unfamiliar-codebase-orientation` is the workflow for the case where nobody on the team knows the code: facts, search, pack, a fixed reading order and an orientation map before any rebuild document. The skill instructs the agent to distinguish observed behavior, documentation, developer intent and proposed architecture; identify blockers rather than invent missing requirements; and keep source references separate from a code-free handoff. These are agent instructions, not deterministic guarantees or verified analysis results.

### Export the skill bundle

```sh
ctxforge skill list
ctxforge skill inspect ctxforge-analyze
ctxforge skill export --output ctxforge-analyze.zip
```

Export produces a deterministic, offline ZIP containing `ctxforge-analyze/SKILL.md`, fifteen reference documents and 27 workflow documents, and prints its SHA-256 checksum. The output file must not already exist. This is one skill slug with multiple supporting workflows—not 27 independently installable skills. It is not a hosted release or a remote download service. The skill instructs the AI agent to produce the requested reconstruction Markdown files only after analyzing a project; it does not pre-fill project-specific facts or guarantee that an agent follows the instructions.

## Detection and multi-target installation

```sh
ctxforge agents list                     # JSON compatibility registry
ctxforge agents inspect cursor           # docs and known limitations
ctxforge agents detect                   # offline machine signals as JSON
ctxforge agents install --agent cursor,kiro --dry-run
ctxforge agents install --agent cursor,kiro
ctxforge agents install --detected --dry-run
ctxforge agents install --agent claude --scope user
ctxforge agents validate --agent cursor
```

Discovery examines executable candidates on PATH for Claude, Codex, Copilot and Kiro CLI; known limited IDE executable locations for Cursor, Kiro and TRAE; Cursor/TRAE PATH launchers; and each target's user configuration directory. Executable paths are evidence only, not proof of identity or authentication. Configuration directories alone do **not** imply installation. Results separate IDE and CLI executable evidence; version, process state, authentication, extension detection, skill activation and actual product compatibility remain unknown. It does not inspect running processes, Windows registry/Start Menu, desktop entries, extensions, package managers or all manual installations. It does not run executables or read credentials. `--detected` selects only targets with executable evidence, so it may miss installations or include unrelated similarly named executables. Review `--dry-run` before installation.

The registry describes documented target features, **not** everything CtxForge implements. Currently only skill files are installed; no rules, commands, custom agents, hooks or settings are written. Native skill support is based on official documentation, not tests in installed products. Minimum versions are unknown. `agents list`, `inspect`, `detect`, `install` and `validate` emit JSON. `--agent all` selects every registered target whether detected or not. User scope writes into your home directory and cannot be combined with a project path. Project scope defaults to the current directory; pass a directory as the last argument.

New files created by `agents install` receive an adjacent `.ctxforge-manifest.json` containing target, scope, canonical skill ID, destination filename, hashes for every bundled file, adapter version and creation time. `agents validate --agent NAME` checks the managed record and current skill against this binary's bundled content; changed or older bundled content reports a conflict. Existing identical skills created by `init` or by a user are left alone and **not adopted**; their ownership is reported as unverified. A failed bundle or manifest write can leave partial or untracked files, which must be reviewed manually. Older single-file installations are preserved as conflicts; there is no automatic migration or overwrite. Multi-target installations may partially succeed; results show each target. Automatic update, uninstall, repair, synchronization and system scope are not implemented. Never remove or replace an existing installation without first reviewing it.

See [integration design and limitations](docs/integrations.md) for the registry, platform probes and adapter extension guidance.

## Optional local inspection commands

The previous deterministic work remains available, but is not required for skill installation or agent analysis:

- `ctxforge extract [--output FILE] [--max-files N] [--tag NAME] [DIRECTORY]` produces the JSON project facts described above. `--max-files` defaults to 20000; `0` scans all.
- `ctxforge inventory [--output FILE] [DIRECTORY]` produces a JSON file inventory with hashes and extension-based language and manifest labels. Output files are created exclusively; the parent must already exist. This command was previously named `analyze`.
- `ctxforge symbols [DIRECTORY]` extracts Go package-level declarations and imports using the Go syntax parser, with hashes and source lines. It does not type-check or evaluate build constraints; invalid and oversized files are reported as issues.
- `ctxforge validate --inventory FILE [DIRECTORY]` compares a prior inventory to a fresh scan. Exit 1 indicates changes or an error; renames are additions and deletions. It is not Git-aware incremental analysis.

These commands do not execute repository scripts or transmit content. They scan ignored and untracked files and exclude `.git` directories and root `.ai-context`. They are not security scanners. Filenames, identifiers, imports and hashes may be sensitive; review before sharing. Do not scan trees concurrently modified by an untrusted party: filesystem operations are not race-hardened and scanning has no overall resource limit.

## Development

`make dev` runs `kill`, checks and build in order; no persistent development process is currently started. `make release` cross-compiles six local binaries; it does not publish, sign or package releases. `make clean` removes `build/`. Exit codes are 0 for success, 1 for failures or stale inventory, and 2 for invalid usage. See [TASKS.md](TASKS.md) and [.checkpoint.md](.checkpoint.md) for current limitations and next work.
