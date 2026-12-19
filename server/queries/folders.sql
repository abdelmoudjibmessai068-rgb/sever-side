-- name: CreateFolder :one
INSERT INTO folders (owner_id, name)
VALUES ($1, $2)
RETURNING *;

-- name: ListFoldersForUser :many
SELECT f.*,
       u.email AS owner_email,
       (SELECT count(*) FROM folder_members fm WHERE fm.folder_id = f.id) AS member_count,
       (SELECT count(*) FROM documents d WHERE d.folder_id = f.id) AS document_count
FROM folders f
JOIN users u ON u.id = f.owner_id
WHERE f.owner_id = $1
   OR EXISTS (SELECT 1 FROM folder_members fm WHERE fm.folder_id = f.id AND fm.user_id = $1)
ORDER BY f.created_at DESC;

-- name: GetFolderForUser :one
SELECT f.*, u.email AS owner_email
FROM folders f
JOIN users u ON u.id = f.owner_id
WHERE f.id = $1
  AND (f.owner_id = $2 OR EXISTS (SELECT 1 FROM folder_members fm WHERE fm.folder_id = f.id AND fm.user_id = $2));

-- name: AddFolderMember :exec
INSERT INTO folder_members (folder_id, user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: RemoveFolderMember :execrows
DELETE FROM folder_members
WHERE folder_id = $1 AND user_id = $2;

-- name: ListFolderMembers :many
SELECT u.id, u.name, u.email, fm.created_at
FROM folder_members fm
JOIN users u ON u.id = fm.user_id
WHERE fm.folder_id = $1
ORDER BY fm.created_at ASC;

-- name: ListDocumentsInFolder :many
SELECT d.*,
       (SELECT count(*) FROM signers s WHERE s.document_id = d.id) AS total_signers,
       (SELECT count(*) FROM signers s WHERE s.document_id = d.id AND s.status = 'signed') AS signed_count
FROM documents d
WHERE d.folder_id = $1
ORDER BY d.created_at DESC;
