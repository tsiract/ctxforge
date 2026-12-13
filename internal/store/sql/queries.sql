-- Every query below is single-table (no JOIN). Retrieval reads `chunks` alone
-- because source/type/metadata are denormalized onto each chunk.

-- name: ListDocuments :many
SELECT id, source, type, scope_id, scope_roles, chunks, created_at, metadata
FROM documents
ORDER BY created_at DESC, id ASC;

-- name: ListDocumentsByVectorStatus :many
SELECT id, source, type, scope_id, scope_roles, chunks, created_at, metadata, vector_status, vector_at
FROM documents
WHERE vector_status = ?
ORDER BY id ASC;

-- name: SetDocumentVectorStatus :exec
UPDATE documents SET vector_status = ?, vector_at = ? WHERE id = ?;

-- name: UpsertDocument :exec
-- Any write invalidates the document's vector-sync state: it is marked pending
-- so the next sync pass re-indexes it, and a stale point can never be trusted.
INSERT INTO documents (id, source, type, scope_id, scope_roles, chunks, created_at, metadata, vector_status, vector_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'pending', '')
ON CONFLICT(id) DO UPDATE SET
  source = excluded.source,
  type = excluded.type,
  scope_id = excluded.scope_id,
  scope_roles = excluded.scope_roles,
  chunks = excluded.chunks,
  created_at = excluded.created_at,
  metadata = excluded.metadata,
  vector_status = 'pending',
  vector_at = '';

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

-- name: ChunksByIDs :many
SELECT id, document_id, content, embedding, scope_id, scope_roles, ord, source, type, metadata
FROM chunks
WHERE id IN (sqlc.slice('ids'));

-- name: ChunksByDocument :many
SELECT id, document_id, content, embedding, scope_id, scope_roles, ord, source, type, metadata
FROM chunks
WHERE document_id = ?
ORDER BY ord ASC;

-- name: CountChunks :one
SELECT COUNT(*) FROM chunks;

-- name: FirstEmbedding :one
-- The embedding of one already-embedded chunk, so the vector index can learn
-- the vector dimension without embedding a probe.
SELECT embedding FROM chunks WHERE length(embedding) > 0 LIMIT 1;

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
