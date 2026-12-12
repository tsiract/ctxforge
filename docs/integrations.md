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

Installation detects direct symlink components, but filesystem operations are not race-hardened and ancestor paths may contain user-controlled links. Only operate on trusted, stable directories. No destructive update or uninstall is provided. Existing settings and agent instructions are never touched.
