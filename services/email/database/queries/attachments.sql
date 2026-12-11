-- name: AddEmailAttachment :one
INSERT INTO email_attachments (
    email_id, file_id, filename, mime_type, file_size_bytes
) VALUES (
    sqlc.arg(email_id),
    sqlc.arg(file_id),
    sqlc.arg(filename),
    sqlc.narg(mime_type),
    sqlc.narg(file_size_bytes)
)
RETURNING id, email_id, file_id, filename, mime_type, file_size_bytes, created_at;

-- name: AddEmailAttachmentForApplication :one
INSERT INTO email_attachments (
    email_id, file_id, filename, mime_type, file_size_bytes
)
SELECT e.id AS email_id,
       sqlc.arg(file_id) AS file_id,
       sqlc.arg(filename) AS filename,
       sqlc.narg(mime_type) AS mime_type,
       sqlc.narg(file_size_bytes) AS file_size_bytes
FROM email_messages e
WHERE e.id = sqlc.arg(email_id)
  AND e.application_id = sqlc.arg(application_id)
RETURNING id, email_id, file_id, filename, mime_type, file_size_bytes, created_at;

-- name: ListEmailAttachments :many
SELECT a.id, a.email_id, a.file_id, a.filename, a.mime_type,
       a.file_size_bytes, a.created_at
FROM email_attachments a
JOIN email_messages e ON e.id = a.email_id
WHERE a.email_id = sqlc.arg(email_id)
  AND e.application_id = sqlc.arg(application_id)
ORDER BY a.created_at, a.id;

-- name: RemoveEmailAttachment :execrows
DELETE FROM email_attachments a
USING email_messages e
WHERE a.id = sqlc.arg(id)
  AND a.email_id = sqlc.arg(email_id)
  AND a.email_id = e.id
  AND e.application_id = sqlc.arg(application_id);
