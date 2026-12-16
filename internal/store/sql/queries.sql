-- Every query below is single-table (no JOIN). Retrieval reads `chunks` alone
-- because source/type/metadata are denormalized onto each chunk.

-- name: ListDocuments :many
SELECT id, source, type, scope_id, scope_roles, chunks, created_at, metadata
FROM documents
ORDER BY created_at DESC, id ASC;

-- name: UpsertDocument :exec
INSERT INTO documents (id, source, type, scope_id, scope_roles, chunks, created_at, metadata)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  source = excluded.source,
  type = excluded.type,
  scope_id = excluded.scope_id,
  scope_roles = excluded.scope_roles,
  chunks = excluded.chunks,
  created_at = excluded.created_at,
  metadata = excluded.metadata;

-- name: DeleteDocument :exec
DELETE FROM documents WHERE id = ?;

-- name: DeleteChunksForDocument :exec
DELETE FROM chunks WHERE document_id = ?;

-- name: InsertChunk :exec
INSERT INTO chunks (id, document_id, content, embedding, scope_id, scope_roles, ord, source, type, metadata)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListChunks :many
SELECT id, document_id, content, embedding, scope_id, scope_roles, ord, source, type, metadata
FROM chunks;

-- name: CountChunks :one
SELECT COUNT(*) FROM chunks;

-- name: GetKV :one
SELECT value FROM kv WHERE key = ?;

-- name: UpsertKV :exec
INSERT INTO kv (key, value) VALUES (?, ?)
ON CONFLICT(key) DO UPDATE SET value = excluded.value;

-- name: GetIntegration :one
SELECT base_url, email, token, scope_id, scope_roles
FROM integrations WHERE id = ?;

-- name: UpsertIntegration :exec
INSERT INTO integrations (id, base_url, email, token, scope_id, scope_roles)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  base_url = excluded.base_url,
  email = excluded.email,
  token = excluded.token,
  scope_id = excluded.scope_id,
  scope_roles = excluded.scope_roles;

-- ---- models (managed AI model catalogue; one table, no joins) ----

-- name: ListModels :many
SELECT id, kind, name, is_default, created_at
FROM models
ORDER BY kind ASC, name ASC;

-- name: GetModel :one
SELECT id, kind, name, is_default, created_at
FROM models WHERE id = ?;

-- name: CountModels :one
SELECT COUNT(*) FROM models;

-- name: UpsertModel :exec
INSERT INTO models (id, kind, name, is_default, created_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  kind = excluded.kind,
  name = excluded.name,
  is_default = excluded.is_default;

-- name: DeleteModel :exec
DELETE FROM models WHERE id = ?;

-- name: ClearDefaultModelsByKind :exec
UPDATE models SET is_default = 0 WHERE kind = ?;

-- name: SetModelDefault :exec
UPDATE models SET is_default = 1 WHERE id = ?;

-- name: DefaultModelByKind :one
SELECT id, kind, name, is_default, created_at
FROM models
WHERE kind = ? AND is_default = 1
ORDER BY created_at DESC
LIMIT 1;

-- ---- events (audit log + deferred job queue) ----

-- name: InsertEvent :exec
INSERT INTO events (id, kind, action, status, subject, detail, result, created_at, updated_at, due_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateEvent :exec
UPDATE events SET status = ?, result = ?, updated_at = ? WHERE id = ?;

-- name: GetEvent :one
SELECT id, kind, action, status, subject, detail, result, created_at, updated_at, due_at
FROM events WHERE id = ?;

-- name: ListEvents :many
SELECT id, kind, action, status, subject, detail, result, created_at, updated_at, due_at
FROM events
ORDER BY created_at DESC, id ASC;

-- name: ListQueuedEvents :many
SELECT id, kind, action, status, subject, detail, result, created_at, updated_at, due_at
FROM events
WHERE status = 'queued' AND (due_at = '' OR due_at <= ?)
ORDER BY created_at ASC;

-- name: DeleteEvent :exec
DELETE FROM events WHERE id = ?;

-- name: ClearEvents :exec
DELETE FROM events;
