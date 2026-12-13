# Open work and priorities

Completed checkpoints are removed; git history keeps the record. This file lists
the outstanding work only. See `README.md` and `HOWTO.md` for what is shipped.

## Skill-first multi-agent integration

- [ ] Add launch flags for the other CLIs only after checking the installed version; today they report that no launch is supported.
- [ ] Verify installation and skill invocation with actual versions of every registered target, including discovery refresh and precedence.
- [ ] Broaden detection: app bundles and package managers, Windows registration and Start Menu, extension relationships, version and running process probes. Distinguish executable candidates from proven application installations; support multiple versions.
- [ ] Implement native rules, commands and hooks only where formats and versions are verified. Native subagent files are generated separately (see Subagents); rules, commands and hooks are not generated yet.
- [ ] Distribute verified binaries and versioned skill bundles with cross-platform installers. Adapter interfaces and signed release automation are explicitly out of scope.
- [ ] Validate that an independent team can rebuild a sampled capability from the generated documents alone, and record where the capability layer still leaks implementation detail.

## CLI fact extraction

- [ ] Parse source syntax for more languages to find routes, handlers and rules instead of file-name signals. Current detection uses markers only.
- [ ] Add real model-based semantic search. The lexicon only covers curated synonyms; full semantic matching needs a model, a download or an API, which this tool deliberately avoids today.
- [ ] Broaden marker coverage: Qt, Unity and Unreal build outputs, per-workspace output for monorepos, and more hosting and data platforms.
- [ ] Read connected design, tracker and wiki tools through their apps. Today the extract records reference files only, and the skill asks the agent to use the app or the export.
- [ ] Split monorepos per workspace. Today a declared framework is one platform entry, not a per-workspace unit.
- [ ] Resolve manifest dependency versions and lockfiles; record declared versions as evidence.
- [ ] Add `--format text` for a short human summary and `--diff` against a previous facts file.

## Subagents

- [ ] Extend native subagent support to more targets as their formats are documented; native rules, commands and hooks are not generated yet.

## "Re-write to" migration planner

- [ ] Add per-target effort estimates and an ordered task breakdown once the migration workflow is validated on a real project.

## Documentation debt

- [ ] Add a recorded example run per client once real client versions are available; the current HOWTO describes the procedure, not a verified session.

## Acceptance principles

No unannounced source transmission or repository code execution; user consent before launching an agent. Preserve existing developer content. Claims must have evidence or be marked unknown. Agent prompts are not enforcement. Cache files are disposable and hold no source text beyond term counts. No license has been selected; ask the owner before adding one.
