-- name: AddEmailRecipient :one
INSERT INTO email_recipients (
    email_id, recipient_type, email_address, display_name, status
) VALUES (
    sqlc.arg(email_id),
    sqlc.arg(recipient_type),
    sqlc.arg(email_address),
    sqlc.narg(display_name),
    COALESCE(sqlc.narg(status), 'pending')
)
RETURNING id, email_id, recipient_type, email_address, display_name, status,
          provider_message_id, error_message, delivered_at, created_at, updated_at;

-- name: AddEmailRecipientForApplication :one
INSERT INTO email_recipients (
    email_id, recipient_type, email_address, display_name, status
)
SELECT e.id AS email_id,
       sqlc.arg(recipient_type) AS recipient_type,
       sqlc.arg(email_address) AS email_address,
       sqlc.narg(display_name) AS display_name,
       COALESCE(sqlc.narg(status), 'pending') AS status
FROM email_messages e
WHERE e.id = sqlc.arg(email_id)
  AND e.application_id = sqlc.arg(application_id)
RETURNING id, email_id, recipient_type, email_address, display_name, status,
          provider_message_id, error_message, delivered_at, created_at, updated_at;

-- name: ListEmailRecipients :many
SELECT r.id, r.email_id, r.recipient_type, r.email_address, r.display_name,
       r.status, r.provider_message_id, r.error_message, r.delivered_at,
       r.created_at, r.updated_at
FROM email_recipients r
JOIN email_messages e ON e.id = r.email_id
WHERE r.email_id = sqlc.arg(email_id)
  AND e.application_id = sqlc.arg(application_id)
ORDER BY r.recipient_type, r.email_address;

-- name: UpdateRecipientDeliveryStatus :execrows
UPDATE email_recipients r
SET status = sqlc.arg(status),
    provider_message_id = COALESCE(sqlc.narg(provider_message_id), r.provider_message_id),
    error_message = sqlc.narg(error_message),
    delivered_at = CASE WHEN sqlc.arg(status) = 'delivered'
                        THEN COALESCE(r.delivered_at, now())
                        ELSE r.delivered_at END,
    updated_at = now()
FROM email_messages e
WHERE r.id = sqlc.arg(id)
  AND r.email_id = e.id
  AND e.application_id = sqlc.arg(application_id);

-- name: GetRecipientDeliveryDetails :one
SELECT r.id, r.email_id, r.recipient_type, r.email_address, r.display_name,
       r.status, r.provider_message_id, r.error_message, r.delivered_at,
       r.created_at, r.updated_at
FROM email_recipients r
JOIN email_messages e ON e.id = r.email_id
WHERE r.id = sqlc.arg(id)
  AND r.email_id = sqlc.arg(email_id)
  AND e.application_id = sqlc.arg(application_id);
