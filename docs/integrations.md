# Integration compatibility and design

The versioned registry is implemented in `internal/registry/registry.go`, reviewed 2026-12-11 against the official links recorded for each target. `ctxforge agents list` exposes the data, including documented capabilities, default native project/user skill roots, sources and limitations. "Documented" does not mean exercised against a particular installed version. Unknown minimum versions and unsupported features are reported rather than guessed.

| Target | Project | User | Notes |
| --- | --- | --- | --- |
| Claude Code | `.claude/skills` | `~/.claude/skills` | Skills can be invoked as commands; subagents and hooks are distinct formats. |
| Codex | `.agents/skills` | `~/.agents/skills` | AGENTS.md is separate from an on-demand skill. |
| Copilot | `.github/skills` | `~/.copilot/skills` | CLI, cloud and editor-extension availability differ. |
| Cursor | `.cursor/skills` | `~/.cursor/skills` | Cursor rules are `.mdc`; personal cloud sync is separate and opt-in. |
| TRAE | `.trae/skills` | `~/.trae/skills` | `.agents/skills` support may need enabling. |
| Kiro | `.kiro/skills` | `~/.kiro/skills` | Steering, custom agents and hooks are separate; trust and custom agent resources matter. |

Each install copies the same embedded `skills/ctxforge-analyze/` bundle, including `SKILL.md`, fifteen references and 26 workflows, without generating always-on rules. The name remains `ctxforge-analyze` for compatibility with existing installations and invocation. Scope `user` uses the home directory; no system-scope installer is implemented. The manifest is an ownership record, not a tamper-proof signature. A file from `init` or a third party is never automatically adopted as managed merely because its bytes match.

Detection performs bounded filesystem metadata probes only. It reports an executable candidate for a known launcher separately from an existing configuration directory. Candidate names or paths can match unrelated executables and do not prove product identity, version, authentication, extension presence, or skill support in that installation. Multiple PATH candidates are retained. The implementation does not inspect system package databases, process lists, Windows registry, Start Menu, desktop launchers, or arbitrary app directories; unsupported probes remain unknown. Fixture-based tests exercise different platform conventions but are not real macOS/Windows installation tests. No automatic CLI or IDE detection should be interpreted as full machine inventory.

The skill tells the agent to start from `ctxforge extract` facts. That command and its package `internal/extract` are language-neutral: they read file names, small text files and dependency manifests only, so no client or platform needs language support. Extending platform detection means adding a marker to `internal/extract/extract.go` with a confidence level and a note about what the marker does not prove, plus a fixture test. Do not report a platform as proven from a generic manifest.

## Extending support

Add a documented target to the registry with verified skill roots, vendor, variants, official source URLs and explicit limitations. Extend bounded detection in `internal/detection` only where executable names and locations have supporting evidence; keep IDE and standalone agent signals separate. Add CLI launch behavior only if the product has a documented interactive interface and model/permission semantics. `internal/agent` owns current skill installation mechanics; target-specific rule, command, agent and hook adapters, a pluggable adapter interface, and conversion and arbitrary third-party resource support are not yet implemented. Add real filesystem tests for project and user roots, conflicts and symlinks, validate on the actual product/version, and update registry verification details; never mark a capability implemented based on a file path alone.

Installation detects direct symlink components, but filesystem operations are not race-hardened and ancestor paths may contain user-controlled links. Only operate on trusted, stable directories. No destructive updates or uninstalls are provided. Existing settings and agent instructions are never touched.
