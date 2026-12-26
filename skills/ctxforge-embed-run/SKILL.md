---
name: ctxforge-embed-run
description: Run a safe, budget-guarded embedding pass into the project's vector store (Qdrant) and keep the .embeddables.md manifest truthful. Use when embedding or re-embedding project files, syncing embeddings to Qdrant, pruning retired content, or checking the daily embedding quota.
---

# Context Forge: embed-run

Drive `ctxforge rag` to load project knowledge into the vector store **without
blowing a shared daily embedding quota**, and keep one human-readable file —
`.embeddables.md` at the project root — that records what was embedded, when, by
which provider, and how much of the daily allowance is left.

This skill never invents a fact about usage. Every number it writes comes from a
`ctxforge rag` command it actually ran (see `references/01-embeddables-log.md`
for the file format).

## Why a log and a guard

Embedding providers meter a **daily allowance** (Cloudflare Workers AI: 10,000
neurons/day per account; other hosted providers: a request/day cap). A run that
crosses the cap either errors mid-batch or silently degrades, and once exhausted
there is nothing to do but wait for 00:00 UTC. So two things matter:

1. **ctxforge enforces the guard itself.** Every embedding command refuses to
   start once a provider reaches **95%** of its allowance and exits non-zero with
   a `*QuotaError`. The run then stops and you do other work until the allowance
   resets. `ctxforge rag quota` is the read-only view of that guard.
2. **`.embeddables.md` is the ledger.** It records the date, the provider, the
   remaining allowance, and which projects share the budget, so the next run
   starts from evidence instead of guessing.

## Procedure

1. **Load the repo's guidance.** Read the project `AGENTS.md` (or `CLAUDE.md` /
   `.cursorrules`) and the project's ctxforge config (`ctxforge.config.json`) and
   secrets (`ctxforge.env`). Never edit `ctxforge.env` into source control.

2. **Check the guard before spending anything.**

   ```sh
   ctxforge rag quota --root . --json      # exit 1 ⇒ a provider is blocked
   ctxforge rag usage --days 1 --json --root .
   ```

   If `rag quota` exits non-zero, **stop**. Record the halt and the reset time in
   `.embeddables.md` and report it. Do not embed for a blocked provider.

3. **Write the candidate manifest.** Create or update `.embeddables.md` with the
   embeddable set *before* embedding: the paths or globs, the deterministic `--id`
   scheme, the `--source` provenance string, the `--type`, and the `--scope`. A
   run that only re-syncs existing embeddings changes nothing here.

4. **Respect the vector-store contract.** Writes go to the SQLite store
   (`.ai-context/ctxforge.db`); `ctxforge rag sync` copies the stored embeddings
   into Qdrant **without regenerating them** (0 new embedding calls). Reach for
   `rag upload` only for content that is genuinely new or changed.

5. **Embed the new or changed items**, one `ctxforge rag upload` per file, with a
   stable id and the real provenance path:

   ```sh
   ctxforge rag upload \
     --file backend/migrations/sqlite/0001_init.sql \
     --id sqlite__0001_init \
     --source backend/migrations/sqlite/0001_init.sql \
     --type text \
     --scope seeklark:engineering
   ```

   `--id` and `--source` matter: without them the id defaults to the file's base
   name (collisions across folders) and the source to the path the file was read
   from (often a temp path). Keep ids deterministic so a rerun updates a document
   instead of duplicating it.

6. **Push to Qdrant and verify.**

   ```sh
   ctxforge rag sync --root . --verify
   ```

   `sync` is idempotent and resumable; `--verify` checks the point count matches
   SQLite and that a sampled chunk round-trips.

7. **Prune retired content.** Remove documents that should no longer be
   searchable (decommissioned services, superseded specs). `rag delete` removes
   the Qdrant vectors before the SQLite rows, so the index never references
   content that no longer exists; it is a dry run unless `--yes` is given:

   ```sh
   ctxforge rag delete --source-prefix .ai-context/reconstruction/retired/ --root .
   ctxforge rag delete --source-prefix .ai-context/reconstruction/retired/ --root . --yes
   ```

   Match by an explicit `--id a,b`, an exact `--source p1,p2`, or a
   `--source-prefix` to drop a whole subtree. Record the removal in the log.
   Never leave vectors for content that no longer exists.

8. **Re-check the budget and append a dated run entry** to `.embeddables.md`:
   the date (UTC), the provider and model used, the items added/updated/removed,
   the requests and neurons spent this run, and the remaining allowance after —
   all read back from `ctxforge rag quota --json` / `ctxforge rag usage --json`.

9. **Commit the log** with the change it describes. `.embeddables.md` is tracked;
   `ctxforge.env` and `*.db` are not.

## Round-robin across projects

One provider account is usually shared by several projects on the same machine,
so their daily budgets are one budget. Two knobs spread the load:

- `CTXFORGE_EMBED_STRATEGY=round-robin` (or `"strategy": "round-robin"` in
  `ctxforge.config.json`) rotates the starting provider across calls, so a chain
  of interchangeable providers is used evenly.
- The chain itself is a way to share load across interchangeable free tiers —
  every provider in it must emit the **same model and dimension**, because they
  all write to one Qdrant collection.

`.embeddables.md` keeps a **round-robin projects** table so it is visible which
projects draw on the same budget and how much each has spent (see the reference).

## Rules

- Never embed when `ctxforge rag quota` reports a blocked provider — the guard is
  the contract, not a suggestion. Report the halt and wait for the 00:00 UTC reset.
- Never write a usage figure you did not read from ctxforge. No estimates in the
  budget section; estimates belong only in a clearly-labelled note.
- Keep ids and `--source` deterministic and real; never let a temp path or a base
  name stand in for provenance.
- `rag sync` reuses stored embeddings and costs 0 embedding calls; prefer it over
  `rag upload` for anything already embedded.
- Keep secrets out of `.embeddables.md` and out of git.
