# Implementation inventory and priorities

## Skill-first multi-agent integration

- [x] Offline deterministic skill ZIP export, listing and inspection with conflict-safe creation.
- [x] Catalog all requested reconstruction output documents with evidence-based generation instructions.
- [x] Maintain one embedded canonical reconstruction skill with fifteen evidence/behavior/operations/writing/CLI/neutrality references and 27 investigation workflows, shared across targets, for any language and platform.
- [x] Define a documentation standard, a capability-abstraction method, a third-party service record format and a technology-neutral rebuild blueprint, so the documents are reusable without the source code.
- [x] Install and verify every bundled reference and workflow, including per-file managed hashes, and preserve older or modified installations as conflicts.
- [x] Document compatibility, official references and limitations for nineteen targets in a versioned registry: Claude, Codex, Copilot, Cursor, TRAE, Kiro, Gemini CLI, OpenCode, Crush, Qwen Code, Amp, Antigravity, Augment, Cline, Kilo Code, Factory Droid, Warp, Devin CLI and Zed.
- [x] Offline detection of limited CLI/IDE executable candidates and configuration directories; avoid treating configuration alone as installation.
- [x] Project/user multi-target installation with dry-run, exclusive writes, conflict preservation and an adjacent hash manifest for newly managed skills.
- [x] Validate a managed installation against the current bundled skill and manifest; retain pre-existing identical skills without adopting them.
- [x] Agent-specific interactive CLI launch for Claude, Codex, Copilot and Kiro with user consent; every other target uses manual chat.
- [x] Real filesystem fixtures, CLI tests, race checks and cross-platform compilation for implemented behavior.
- [ ] Add launch flags for the other CLIs only after checking the installed version; today they report that no launch is supported.
- [ ] Verify installation and skill invocation with actual versions of every registered target, including discovery refresh and precedence.
- [ ] Broaden detection: app bundles and package managers, Windows registration and Start Menu, extension relationships, version and running process probes. Distinguish executable candidates from proven application installations; support multiple versions.
- [ ] Implement proper adapter interfaces and support native rules, commands, agents and hooks only where formats and versions are verified. No such files are currently generated.
- [ ] Add arbitrary skill resource handling, conversion/compatibility validation, safe update, uninstall, repair, synchronization and ownership migration.
- [ ] Distribute verified binaries and versioned skill bundles with cross-platform installers; implement signed release automation.
- [ ] Validate that an independent team can rebuild a sampled capability from the generated documents alone, and record where the capability layer still leaks implementation detail.

## CLI fact extraction

- [x] `ctxforge extract` reports language-neutral facts: purpose, frameworks, platforms with kind, confidence, evidence and non-proof notes; language file counts; manifests; declared dependency groups for npm, Composer, Go, Cargo, Python, Ruby, Maven, Gradle, Swift, pubspec, Tauri and .NET project files; topic signals; documents and config files; totals and limitations.
- [x] `purpose` gives one orientation label (`web-application`, `cli-tool`, `library`, `monorepo`, `multi-platform`, `documentation-only`, `unknown` and others) with reasons based on markers and package signals.
- [x] `frameworks` matches declared names per ecosystem (`node`, `python`, `ruby`, `php`, `go`, `rust`, `jvm`, `dotnet`, `dart`, `swift`) against a rule table, including test and deployment tooling.
- [x] `--output` creates exclusively, `--max-files` bounds the scan, `--tag` gives a machine-checkable presence test with exit code 1 when absent.
- [x] Fixture tests for Laravel/PHP, iOS/macOS bundle, Tauri, containers, a game marker and truncation, plus Django, FastAPI, ASP.NET Core EF Core, npm `bin`, npm `workspaces`, Bun, serverless and external tool evidence.
- [x] `ctxforge search --query TEXT` ranks files by lexical similarity using a local signed-hashing TF-IDF index; the cache is one file and reuses unchanged files by size and modification time.
- [x] `ctxforge pack` writes one bounded context document with a reason per file and an omitted list.
- [ ] Parse source syntax for more languages to find routes, handlers and rules instead of file-name signals. Current detection uses markers only.
- [ ] Add semantic search. Lexical similarity cannot match different words for the same idea; that needs a model, a download or an API, which this tool deliberately avoids today.
- [ ] Broaden marker coverage: Qt, Unity and Unreal build outputs, per-workspace output for monorepos, and more hosting and data platforms.
- [ ] Read connected design, tracker and wiki tools through their apps. Today the extract records reference files only, and the skill asks the agent to use the app or the export.
- [ ] Split monorepos per workspace. Today a declared framework is one platform entry, not a per-workspace unit.
- [ ] Resolve manifest dependency versions and lockfiles; record declared versions as evidence.
- [ ] Add `--format text` for a short human summary and `--diff` against a previous facts file.

## Existing optional deterministic tools

- [x] File inventory, Go syntax extraction and inventory freshness comparison remain as `inventory`, `symbols` and `validate`.
- [ ] Git-aware incremental analysis, general language parsing beyond `symbols`, evidence graph and reconstruction remain unimplemented and are not prerequisites for skill installation.

## Documentation debt

- [x] README explains the CLI fact workflow, search, pack and the client table, and points to HOWTO.md.
- [x] HOWTO.md covers Laravel, iOS app and game, Tauri, Node.js/Bun/Lambda, front ends, design and tracker tools, unfamiliar codebases, Windows/Linux/macOS, and all nineteen clients.
- [x] Removed duplicate client and install prose from `docs/integrations.md`; that file now holds registry rules and extension guidance only.
- [ ] Add a recorded example run per client once real client versions are available; the current HOWTO describes the procedure, not a verified session.

## Acceptance principles

No unannounced source transmission or repository code execution; user consent before launching an agent. Preserve existing developer content. Claims must have evidence or be marked unknown. Agent prompts are not enforcement. Cache files are disposable and hold no source text beyond term counts. No license has been selected; ask the owner before adding one.
