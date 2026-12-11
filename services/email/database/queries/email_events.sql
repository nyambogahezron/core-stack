-- name: RecordEmailEvent :one
INSERT INTO email_events (
    email_id, application_id, event_type, event_data, occurred_at
) SELECT
    e.id,
    e.application_id,
    sqlc.arg(event_type) AS event_type,
    COALESCE(sqlc.narg(event_data), '{}'::jsonb) AS event_data,
    COALESCE(sqlc.narg(occurred_at), now()) AS occurred_at
FROM email_messages e
WHERE e.id = sqlc.arg(email_id)
  AND e.application_id = sqlc.arg(application_id)
RETURNING id, email_id, application_id, event_type, event_data, occurred_at;

-- name: ListEmailEvents :many
SELECT ev.id, ev.email_id, ev.application_id, ev.event_type,
       ev.event_data, ev.occurred_at
FROM email_events ev
JOIN email_messages e ON e.id = ev.email_id
WHERE ev.email_id = sqlc.arg(email_id)
  AND ev.application_id = sqlc.arg(application_id)
  AND e.application_id = sqlc.arg(application_id)
ORDER BY ev.occurred_at DESC, ev.id DESC;

-- name: ListRecentApplicationEmailEvents :many
SELECT id, email_id, application_id, event_type, event_data, occurred_at
FROM email_events
WHERE application_id = sqlc.arg(application_id)
  AND occurred_at >= sqlc.arg(since)
ORDER BY occurred_at DESC, id DESC
LIMIT sqlc.arg(limit_count);
