# Context Forge

Context Forge installs a shared codebase-investigation skill into your project and launches a supported AI coding agent to use it. The skill is maintained in this repository and embedded in the standalone binary; installation does not download anything or require a development runtime. This is an early implementation, not a finished reconstruction platform.

## Quick start

Build from source with Go 1.23 or later:

```sh
make check
make build
cd /path/to/your/project
/path/to/ctxforge/build/ctxforge init
/path/to/ctxforge/build/ctxforge analyze
```

`init` asks which agent to configure and installs the bundled `ctxforge-analyze` skill in the current directory. Use `ctxforge init --agent claude` (or `codex`, `copilot`, `trae`, `kiro`) to select directly. A different project directory may be passed as the final argument. Existing identical files are left alone; modified or conflicting files are never overwritten. Re-running a newer binary with a different bundled skill will report a conflict rather than update it automatically.

`analyze` detects supported agent executables on `PATH`, asks which one to launch, asks for a model and, where supported by this launcher, reasoning effort, and requests consent before starting an interactive session with an initial instruction to use the installed skill. Leave model or effort blank to use the agent's settings. Available models depend on the agent, account and version; Context Forge does not invent a model list. For Copilot and Kiro, select effort in the agent's `/model` menu. For TRAE, open the project in the IDE and ask its chat to use `ctxforge-analyze`; automatic TRAE chat injection is not implemented.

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
| TRAE | `.trae/skills/ctxforge-analyze/SKILL.md` | IDE chat, manual |
| Kiro | `.kiro/skills/ctxforge-analyze/SKILL.md` | `kiro-cli chat` |

Discovery is limited to these four CLI executables; Context Forge does not yet detect every installed IDE, tool, model, or account. CLI flags and skill discovery depend on the installed agent version. If a launch fails, check the agent's own help and authentication. On supported clients, invoke `/ctxforge-analyze` in chat if needed; Codex uses its skill selector or `$ctxforge-analyze`. The initial prompt requests use of the skill but is not a guarantee of explicit slash-command dispatch.

Agent conventions were checked against [Claude Code](https://code.claude.com/docs/en/skills), [Codex](https://developers.openai.com/codex/skills), [Copilot](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-skills), [TRAE](https://docs.trae.ai/ide/skills), and [Kiro](https://kiro.dev/docs/skills/). Their formats and flags may evolve.

## Optional local inspection commands

The previous deterministic work remains available, but is not required for skill installation or agent analysis:

- `ctxforge inventory [--output FILE] [DIRECTORY]` produces a JSON file inventory with hashes and extension-based language and manifest labels. Output files are created exclusively; the parent must already exist. This command was previously named `analyze`.
- `ctxforge symbols [DIRECTORY]` extracts Go package-level declarations and imports using the Go syntax parser, with hashes and source lines. It does not type-check or evaluate build constraints; invalid and oversized files are reported as issues.
- `ctxforge validate --inventory FILE [DIRECTORY]` compares a prior inventory to a fresh scan. Exit 1 indicates changes or an error; renames are additions and deletions. It is not Git-aware incremental analysis.

These commands do not execute repository scripts or transmit content. They scan ignored and untracked files and exclude `.git` directories and root `.ai-context`. They are not security scanners. Filenames, identifiers, imports and hashes may be sensitive; review before sharing. Do not scan trees concurrently modified by an untrusted party: filesystem operations are not race-hardened and scanning has no overall resource limit.

## Development

`make dev` runs `kill`, checks and build in order; no persistent development process is currently started. `make release` cross-compiles six local binaries; it does not publish, sign or package releases. `make clean` removes `build/`. Exit codes are 0 for success, 1 for failures or stale inventory, and 2 for invalid usage. See [TASKS.md](TASKS.md) and [.checkpoint.md](.checkpoint.md) for current limitations and next work.
