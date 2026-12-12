# Implementation inventory and priorities

## Skill-first multi-agent integration

- [x] Offline deterministic skill ZIP export, listing and inspection with conflict-safe creation.
- [x] Catalog all requested reconstruction output documents with evidence-based generation instructions.
- [x] Maintain one embedded canonical reconstruction skill with fifteen evidence/behavior/operations/writing/CLI/neutrality references and 26 investigation workflows, shared across targets, for any language and platform.
- [x] Define a documentation standard, a capability-abstraction method, a third-party service record format and a technology-neutral rebuild blueprint, so the documents are reusable without the source code.
- [x] Install and verify every bundled reference and workflow, including per-file managed hashes, and preserve older or modified installations as conflicts.
- [x] Document compatibility, official references and limitations for Claude, Codex, Copilot, Cursor, TRAE and Kiro in a versioned registry.
- [x] Offline detection of limited CLI/IDE executable candidates and configuration directories; avoid treating configuration alone as installation.
- [x] Project/user multi-target installation with dry-run, exclusive writes, conflict preservation and an adjacent hash manifest for newly managed skills.
- [x] Validate a managed installation against the current bundled skill and manifest; retain pre-existing identical skills without adopting them.
- [x] Agent-specific interactive CLI launch for Claude, Codex, Copilot and Kiro with user consent; IDE-only targets use manual chat.
- [x] Real filesystem fixtures, CLI tests, race checks and cross-platform compilation for implemented behavior.
- [ ] Verify installation and skill invocation with actual versions of all six targets, including discovery refresh and precedence.
- [ ] Broaden detection: app bundles and package managers, Windows registration and Start Menu, extension relationships, version and running process probes. Distinguish executable candidates from proven application installations; support multiple versions.
- [ ] Implement proper adapter interfaces and support native rules, commands, agents and hooks only where formats and versions are verified. No such files are currently generated.
- [ ] Add arbitrary skill resource handling, conversion/compatibility validation, safe update, uninstall, repair, synchronization, ownership migration and atomic conflict handling.
- [ ] Implement safe resource-bounded, race-resistant filesystem access, and validate symlink/ancestor handling on each platform.
- [ ] Distribute verified binaries and versioned skill bundles with cross-platform installers; implement signed release automation.
- [ ] Evaluate the investigation skill on representative real systems and report quality and uncertainty honestly.
- [ ] Validate that an independent team can rebuild a sampled capability from the generated documents alone, and record where the capability layer still leaks implementation detail.

## CLI fact extraction

- [x] `ctxforge extract` reports language-neutral facts: platforms with kind, confidence, evidence and non-proof notes; language file counts; manifests; declared dependency groups for npm, Composer, Go, Cargo, Python, Ruby, Maven, Gradle, Swift and Tauri; topic signals; documents and config files; totals and limitations.
- [x] `--output` creates exclusively, `--max-files` bounds the scan, `--tag` gives a machine-checkable presence test with exit code 1 when absent.
- [x] Fixture tests for Laravel/PHP, iOS/macOS bundle, Tauri, containers, a game marker and truncation.
- [x] JavaScript facts: `node` and `bun` languages, `bun-project`, `react`/`svelte`/`vue`/`react-native`/`expo`/`front-end`, `nodejs-backend`, `aws-lambda`, `aws-cdk`, `serverless`, `electron`, and `external_tools_evidence` for design, tracker and wiki reference files.
- [x] Workflows `nodejs-bun-and-serverless`, `web-front-ends` and `design-trackers-and-knowledge-tools` for Node.js, Bun, function platforms, browser front ends, and design, tracker and wiki sources.
- [ ] Parse source syntax for more languages to find routes, handlers and rules instead of file-name signals. Current detection uses markers only.
- [ ] Broaden marker coverage: Qt, .NET UI, Kotlin Multiplatform, Unity and Unreal build outputs, monorepo workspaces, and per-workspace output. Electron, React Native and Expo are markers only; their build outputs are not read.
- [ ] Read connected design, tracker and wiki tools through their apps. Today the extract records reference files only, and the skill asks the agent to use the app or the export. No app integration is implemented.
- [ ] Separate client-side and server-side behavior for monorepos and shared API clients. Today a declared framework is one platform entry, not a per-workspace unit.
- [ ] Resolve manifest dependency versions and lockfiles; record declared versions as evidence.
- [ ] Add `--format text` for a short human summary and `--diff` against a previous facts file.

## Existing optional deterministic tools

- [x] File inventory, Go syntax extraction and inventory freshness comparison remain as `inventory`, `symbols` and `validate`.
- [ ] Git-aware incremental analysis, general language parsing beyond `symbols`, evidence graph and reconstruction remain unimplemented and are not prerequisites for skill installation.

## Documentation debt

- [x] README explains the CLI fact workflow and points to HOWTO.md.
- [x] HOWTO.md covers Laravel, iOS app and game, Tauri, other system kinds, Windows/Linux/macOS, and Claude/Codex/Copilot/Cursor/TRAE/Kiro.
- [ ] Add a recorded example run per client once real client versions are available; the current HOWTO describes the procedure, not a verified session.
- [x] HOWTO.md covers Node.js, Bun, AWS Lambda and other serverless targets, React/Svelte/Vue front ends, and design, tracker and wiki tools.

## Acceptance principles

No unannounced source transmission or repository code execution; user consent before launching an agent. Preserve existing developer content. Claims must have evidence or be marked unknown. Agent prompts are not enforcement. No license has been selected; ask the owner before adding one.
