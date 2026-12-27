# The `.embeddables.md` log

One tracked file at the **project root**, `.embeddables.md`, records everything a
future run needs to know about embedding this project into the vector store: the
candidate set, the last measured daily budget, which projects share that budget,
and a dated run log. The `ctxforge-embed-run` skill is its writer.

Every number in the file is copied from a command that was actually run
(`ctxforge rag quota --json`, `ctxforge rag usage --json`). Nothing is estimated
unless it is under a heading that says so.

## Sections

### 1. Header

```markdown
# Embeddables — <project>

_Last run: <YYYY-MM-DD HH:MM UTC> · by: ctxforge-embed-run_
```

### 2. Budget snapshot (per provider)

The provider's daily allowance and the guard state, from `ctxforge rag quota
--json`. `Used`, `Limit`, `Unit`, `Remaining` and `Blocked` are the fields of one
`rag.QuotaStatus` object.

```markdown
## Daily budget (UTC)

| Provider | Day | Used | Limit | Unit | Remaining | Guard | Source |
| --- | --- | ---: | ---: | --- | ---: | --- | --- |
| cloudflare | 2026-12-26 | 4460 | 10000 | neurons | 5540 | ok (44.6%) | cloudflare-analytics |
```

- **Unit** is `neurons` for Cloudflare Workers AI (the metered figure) and
  `requests` otherwise.
- **Guard** is `ok` below 95%, `HALTED` at or above 95%, or `no cap` when no limit
  is configured. A `HALTED` row means embedding stopped: record the reset time
  (00:00 UTC of the following day) and do not embed until then.
- **Source** is `cloudflare-analytics` when the provider's own usage API supplied
  the figure, or `local-ledger` when ctxforge's own call ledger did.

### 3. Round-robin projects

The other projects on this machine that draw on the **same** budget, so it is
visible when one run is spending another's headroom. Read the strategy from
`ctxforge.config.json` `embedding.strategy` and the chain from
`embedding.fallback`.

```markdown
## Round-robin projects sharing this budget

| Project | Strategy | Chain | Last embedded | Notes |
| --- | --- | --- | --- | --- |
| seeking-modernized | first | cloudflare | 2026-12-26 | 4460 neurons used today |
```

### 4. Embeddable set (the manifest)

What should be in the vector store, and how each item is identified. This is the
part that changes when the *set* changes, not when a run happens.

```markdown
## Embeddable set

| Selector (path / glob) | Id scheme | Source | Type | Scope |
| --- | --- | --- | --- | --- |
| `backend/migrations/sqlite/*.sql` | `sqlite__<name>` | path as-is | text | seeklark:engineering |
| `backend/crates/**/*.rs` | `rust__<pkg>__<name>` | path as-is | text | seeklark:engineering |
| `frontend/src/**/*.svelte` | `svelte__<name>` | path as-is | text | seeklark:engineering |
```

### 5. Run log (append-only)

One entry per run, newest last. Each entry is the evidence a later run reads to
decide what is already done and what budget is left.

```markdown
## Run log

### 2026-12-26 — cloudflare `@cf/baai/bge-base-en-v1.5`

- Added: `legacy-source/serverless.md`, `react.md`, `laravel.md` (+1 re-index)
- Removed: —
- Requests this run: 34 · Neurons this run: 236
- Budget after: 4224 → 4460/10000 neurons (44.6% used, 5540 remaining)
- Verified: `ctxforge rag sync --verify` → point count matches SQLite
- Note: —
```

## Rules

- The file is **append-only** except for sections 1–3 (header, budget, round-robin),
  which are overwritten with the latest measured values each run.
- Never delete a run-log entry; a removal is recorded, not erased.
- Never put a secret, a token, or a personal path in the file. Provenance is the
  repo-relative path, not a home or temp directory.
- If `ctxforge rag quota` is blocked, the run-log entry still gets written — with
  `Embedding: HALTED at the 95% guard`, the reset time, and no items embedded.
