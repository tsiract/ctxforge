-- Flat schema for the local Context Forge store. There are no foreign keys and
-- no joined tables: document provenance is denormalized onto every chunk row so
-- retrieval is a straight scan of one table. See sqlc.yaml and queries.sql.

CREATE TABLE IF NOT EXISTS documents (
  id            TEXT PRIMARY KEY,
  source        TEXT NOT NULL DEFAULT '',
  type          TEXT NOT NULL DEFAULT '',
  scope_id      TEXT NOT NULL DEFAULT '',
  scope_roles   TEXT NOT NULL DEFAULT '[]',
  chunks        INTEGER NOT NULL DEFAULT 0,
  created_at    TEXT NOT NULL DEFAULT '',
  metadata      TEXT NOT NULL DEFAULT '{}',
  -- vector_status tracks whether this document's chunks are in the vector
  -- index: 'pending' (never synced), 'synced', or 'error' (a failed upsert the
  -- retry pass must pick up). vector_at is the RFC3339 time of the last sync.
  vector_status TEXT NOT NULL DEFAULT 'pending',
  vector_at     TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS chunks (
  id          TEXT PRIMARY KEY,
  document_id TEXT NOT NULL,
  content     TEXT NOT NULL,
  embedding   BLOB,
  scope_id    TEXT NOT NULL DEFAULT '',
  scope_roles TEXT NOT NULL DEFAULT '[]',
  ord         INTEGER NOT NULL DEFAULT 0,
  source      TEXT NOT NULL DEFAULT '',
  type        TEXT NOT NULL DEFAULT '',
  metadata    TEXT NOT NULL DEFAULT '{}'
);

CREATE INDEX IF NOT EXISTS idx_chunks_document ON chunks(document_id);

CREATE TABLE IF NOT EXISTS kv (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS integrations (
  id          TEXT PRIMARY KEY,
  base_url    TEXT NOT NULL DEFAULT '',
  email       TEXT NOT NULL DEFAULT '',
  token       TEXT NOT NULL DEFAULT '',
  scope_id    TEXT NOT NULL DEFAULT '',
  scope_roles TEXT NOT NULL DEFAULT '[]'
);

-- events is both the audit log and the deferred job queue: every UI process
-- writes a row, and anything with status 'queued' is drained by the runner.
-- It is flat, like every other table here (no foreign keys, no joins).
CREATE TABLE IF NOT EXISTS events (
  id         TEXT PRIMARY KEY,
  kind       TEXT NOT NULL DEFAULT '',
  action     TEXT NOT NULL DEFAULT '',
  status     TEXT NOT NULL DEFAULT 'done',
  subject    TEXT NOT NULL DEFAULT '',
  detail     TEXT NOT NULL DEFAULT '',
  result     TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL DEFAULT '',
  due_at     TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_events_status ON events(status);

-- usage_events is a local, day-bucketed ledger of embedding calls. It gives a
-- determinable "how much did we use today" total for every provider, including
-- the ones that expose no usage API of their own. It is flat like the rest of
-- the schema: one row per (day, provider, model, kind), accumulated in place so
-- a concurrent embedder is a single atomic upsert with no join. All times are
-- UTC; `day` is YYYY-MM-DD so a daily rollup is a direct key lookup.
CREATE TABLE IF NOT EXISTS usage_events (
  day        TEXT NOT NULL DEFAULT '',
  provider   TEXT NOT NULL DEFAULT '',
  model      TEXT NOT NULL DEFAULT '',
  kind       TEXT NOT NULL DEFAULT 'embed',
  requests   INTEGER NOT NULL DEFAULT 0,
  inputs     INTEGER NOT NULL DEFAULT 0,
  chars      INTEGER NOT NULL DEFAULT 0,
  tokens     INTEGER NOT NULL DEFAULT 0,
  updated_at TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (day, provider, model, kind)
);
