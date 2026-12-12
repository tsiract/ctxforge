# Implementation inventory and priorities

## Skill-first multi-agent integration

- [x] Offline deterministic skill ZIP export, listing and inspection with conflict-safe creation.
- [x] Catalog all requested reconstruction output documents with evidence-based generation instructions.
- [x] Maintain one embedded canonical reconstruction skill and nine evidence/behavior/operations/readiness references and 18 investigation workflows, shared across targets.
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

## Existing optional deterministic tools

- [x] File inventory, Go syntax extraction and inventory freshness comparison remain as `inventory`, `symbols` and `validate`.
- [ ] Git-aware incremental analysis, general language parsing, evidence graph and reconstruction remain unimplemented and are not prerequisites for skill installation.

## Acceptance principles

No unannounced source transmission or repository code execution; user consent before launching an agent. Preserve existing developer content. Claims must have evidence or be marked unknown. Agent prompts are not enforcement. No license has been selected; ask the owner before adding one.
