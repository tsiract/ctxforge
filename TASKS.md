# Implementation inventory

## Current milestone: foundation

- [x] Go module and standalone CLI; explicit unsupported-command errors.
- [x] Deterministic file inventory with SHA-256 evidence, filename-only language/manifest recognition, and optional Git HEAD metadata.
- [x] No symlink traversal during normal walking; exclude Git metadata and generated context; fail on read errors.
- [x] JSON stdout and exclusive output creation; preserve existing artifacts.
- [x] Unit and CLI integration tests; Makefile workflow and cross-platform compilation targets.
- [ ] Harden filesystem access against concurrent symlink replacement; bound resource use for hostile or very large repositories.
- [ ] Add Git-aware changed-file tracking (including rename/delete), robust worktree identity and freshness model.
- [x] Compare inventory snapshots for added, modified and deleted files; report stale status without changing artifacts.
- [ ] Add safe managed artifact regeneration, full validation, and conflict detection.

## Subsequent milestones (not implemented)

- [ ] M2: expand structural parsers, symbols, imports and genuinely supported language coverage.
  - [x] Go standard-library AST extraction of package-level declarations and imports with source hashes and syntax-error reporting.
  - [ ] Tree-sitter and additional languages; type and dependency resolution; build-constraint evaluation.
- [ ] M3–M4: evidence-backed applications, endpoints, relationships, graph and integrations.
- [ ] M5: versioned context schemas, evidence provenance, generation and validation.
- [ ] M6: security, CI/CD, infrastructure and deployment discovery, distinguishing configuration from runtime.
- [ ] M7: targeted clarification questions and answer provenance, persistence and contradictions.
- [ ] M8: justified scoring and graph-aware incremental maintenance.
- [ ] M9: universal skill, verified agent conventions, secure distribution and installers.
- [ ] M10: optional provider-independent intelligence with explicit disclosure and consent.
- [ ] M11: hardening, representative fixtures, release governance and automation.

Acceptance for each future item: real end-to-end implementation, meaningful tests and documentation, explicit limitations, evidence for factual claims, no destructive writes, and no unsupported claims. No license has been selected; request owner direction before adding one.
