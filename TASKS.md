# Implementation inventory and priorities

## Product direction: skill-first

- [x] Ship a shared, repository-maintained codebase-investigation skill embedded in the binary.
- [x] `init` installs the skill in the current project for Claude Code, Codex, Copilot, TRAE or Kiro; preserve existing modifications and reject symlink directory components.
- [x] `analyze` detects supported CLI executables, prompts for selection and model/effort where supported, obtains consent, and launches an interactive agent with an initial skill-use instruction.
- [x] Unit and process-level tests for installation, conflict preservation, selection, flags and consent; verified cross-platform compilation.
- [ ] Verify the installed skill and initial prompt in actual versions of each supported agent; authentication, model availability, behavior and slash-command handling are not controlled by Context Forge.
- [ ] Discover more agent versions, installed IDEs, models and tools safely; use provider-supported catalogs where available. Support model/effort selection for Copilot and Kiro before the first agent turn when a verified interface exists.
- [ ] Investigate a documented TRAE chat launch/injection API; until then use IDE chat manually.
- [ ] Support skill updates/uninstallation with versioned provenance, safe conflict handling, explicit scope, dry runs, and preservation of user changes.
- [ ] Distribute verified versioned binaries and skill bundles; provide safe cross-platform installers and release automation.
- [ ] Expand the skill's workflows and references; test with representative real repositories and evaluate quality without fabricating results.
- [ ] Harden installation and verification against concurrent hostile filesystem changes, symlink races and resource exhaustion.

## Existing optional deterministic tools

- [x] File inventory, Go syntax extraction and inventory freshness comparison remain as `inventory`, `symbols` and `validate`.
- [ ] Git-aware incremental analysis, general language parsing, evidence graph and reconstruction remain unimplemented and are not prerequisites for skill installation.

## Acceptance principles

No unannounced source transmission or repository code execution; user consent before launching an agent. No overwrite of existing developer content. Claims must have evidence or be marked unknown. Do not imply an AI agent has followed the skill or completed reconstruction without verification. No license has been selected; ask the owner before adding one.
