-- name: CreateDocument :one
INSERT INTO documents (owner_id, folder_id, title, filename, storage_key, content_type, size_bytes, sha256_hex)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListDocumentsForUser :many
SELECT d.*,
       COALESCE(f.name, '') AS folder_name,
       (SELECT count(*) FROM signers s WHERE s.document_id = d.id) AS total_signers,
       (SELECT count(*) FROM signers s WHERE s.document_id = d.id AND s.status = 'signed') AS signed_count
FROM documents d
LEFT JOIN folders f ON f.id = d.folder_id
WHERE (
    d.owner_id = $1
    OR EXISTS (
        SELECT 1 FROM folder_members fm
        WHERE fm.folder_id = d.folder_id AND fm.user_id = $1
    )
)
AND ($2 = '' OR d.title ILIKE '%' || $2 || '%' OR d.filename ILIKE '%' || $2 || '%')
ORDER BY d.created_at DESC;

-- name: GetDocumentForUser :one
SELECT d.*, COALESCE(f.name, '') AS folder_name
FROM documents d
LEFT JOIN folders f ON f.id = d.folder_id
WHERE d.id = $1
  AND (
      d.owner_id = $2
      OR EXISTS (
          SELECT 1 FROM folder_members fm
          WHERE fm.folder_id = d.folder_id AND fm.user_id = $2
      )
  );

-- name: GetDocumentByID :one
SELECT * FROM documents
WHERE id = $1;

-- name: UpdateDocumentStatus :exec
UPDATE documents
SET status = $2
WHERE id = $1;

-- name: SetDocumentFolder :exec
UPDATE documents
SET folder_id = $2
WHERE id = $1 AND owner_id = $3;

-- name: AddSigner :one
INSERT INTO signers (document_id, name, email, token)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: ListSignersByDocument :many
SELECT * FROM signers
WHERE document_id = $1
ORDER BY created_at ASC;

-- name: GetSignerByToken :one
SELECT * FROM signers
WHERE token = $1;

-- name: DeletePendingSigner :execrows
DELETE FROM signers
WHERE id = $1 AND document_id = $2 AND status = 'pending';

-- name: MarkSignerStatus :one
UPDATE signers
SET status = $2,
    signed_at = now()
WHERE id = $1 AND status = 'pending'
RETURNING *;

-- name: CountPendingSigners :one
SELECT count(*) FROM signers
WHERE document_id = $1 AND status <> 'signed';

-- name: CreateAuditEvent :one
INSERT INTO audit_events (document_id, actor_type, actor_label, action, details, ip_address, user_agent)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListAuditEventsByDocument :many
SELECT * FROM audit_events
WHERE document_id = $1
ORDER BY created_at ASC, id ASC;
