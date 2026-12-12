-- name: CreateEmail :one
INSERT INTO email_messages (
    application_id,
    template_id,
    template_version_id,
    sender_name,
    sender_email,
    subject,
    html_body,
    text_body,
    message_metadata,
    priority,
    status,
    scheduled_at,
    idempotency_key
) VALUES (
    sqlc.arg(application_id),
    sqlc.narg(template_id),
    sqlc.narg(template_version_id),
    sqlc.narg(sender_name),
    sqlc.arg(sender_email),
    sqlc.arg(subject),
    sqlc.narg(html_body),
    sqlc.narg(text_body),
    COALESCE(sqlc.narg(message_metadata), '{}'::jsonb),
    COALESCE(sqlc.narg(priority), 3),
    COALESCE(sqlc.narg(status), 'queued'),
    COALESCE(sqlc.narg(scheduled_at), now()),
    sqlc.narg(idempotency_key)
)
RETURNING id, application_id, template_id, template_version_id, sender_name,
          sender_email, subject, html_body, text_body, message_metadata,
          priority, status, scheduled_at, idempotency_key, created_at, updated_at,
          sent_at, completed_at, processing_started_at, lease_owner,
          lease_expires_at, next_retry_at, retry_count;

-- name: GetEmailByID :one
SELECT id, application_id, template_id, template_version_id, sender_name,
       sender_email, subject, html_body, text_body, message_metadata,
       priority, status, scheduled_at, idempotency_key, created_at, updated_at,
       sent_at, completed_at, processing_started_at, lease_owner,
       lease_expires_at, next_retry_at, retry_count
FROM email_messages
WHERE id = sqlc.arg(id) AND application_id = sqlc.arg(application_id);

-- name: GetEmailByIdempotencyKey :one
SELECT id, application_id, template_id, template_version_id, sender_name,
       sender_email, subject, html_body, text_body, message_metadata,
       priority, status, scheduled_at, idempotency_key, created_at, updated_at,
       sent_at, completed_at, processing_started_at, lease_owner,
       lease_expires_at, next_retry_at, retry_count
FROM email_messages
WHERE application_id = sqlc.arg(application_id)
  AND idempotency_key = sqlc.arg(idempotency_key);

-- name: ListEmailsByApplication :many
SELECT id, application_id, template_id, template_version_id, sender_name,
       sender_email, subject, html_body, text_body, message_metadata,
       priority, status, scheduled_at, idempotency_key, created_at, updated_at,
       sent_at, completed_at, processing_started_at, lease_owner,
       lease_expires_at, next_retry_at, retry_count
FROM email_messages
WHERE application_id = sqlc.arg(application_id)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_count)
OFFSET sqlc.arg(offset_count);

-- name: ListEmailsByFilters :many
SELECT e.id, e.application_id, e.template_id, e.template_version_id,
       e.sender_name, e.sender_email, e.subject, e.html_body, e.text_body,
       e.message_metadata, e.priority, e.status, e.scheduled_at,
       e.idempotency_key, e.created_at, e.updated_at, e.sent_at, e.completed_at,
       e.processing_started_at, e.lease_owner, e.lease_expires_at,
       e.next_retry_at, e.retry_count
FROM email_messages e
WHERE e.application_id = sqlc.arg(application_id)
  AND (sqlc.narg(status)::text IS NULL OR e.status = sqlc.narg(status))
  AND (sqlc.narg(created_from)::timestamptz IS NULL
       OR e.created_at >= sqlc.narg(created_from))
  AND (sqlc.narg(created_to)::timestamptz IS NULL
       OR e.created_at < sqlc.narg(created_to))
  AND (sqlc.narg(recipient_email)::text IS NULL OR EXISTS (
      SELECT 1
      FROM email_recipients r
      WHERE r.email_id = e.id
        AND r.email_address = sqlc.narg(recipient_email)
  ))
ORDER BY e.created_at DESC, e.id DESC
LIMIT sqlc.arg(limit_count)
OFFSET sqlc.arg(offset_count);

-- name: ListEmailsByApplicationAndStatus :many
SELECT id, application_id, template_id, template_version_id, sender_name,
       sender_email, subject, html_body, text_body, message_metadata,
       priority, status, scheduled_at, idempotency_key, created_at, updated_at,
       sent_at, completed_at, processing_started_at, lease_owner,
       lease_expires_at, next_retry_at, retry_count
FROM email_messages
WHERE application_id = sqlc.arg(application_id)
  AND status = sqlc.arg(status)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_count)
OFFSET sqlc.arg(offset_count);

-- name: ListEmailsByApplicationAndCreatedRange :many
SELECT id, application_id, template_id, template_version_id, sender_name,
       sender_email, subject, html_body, text_body, message_metadata,
       priority, status, scheduled_at, idempotency_key, created_at, updated_at,
       sent_at, completed_at, processing_started_at, lease_owner,
       lease_expires_at, next_retry_at, retry_count
FROM email_messages
WHERE application_id = sqlc.arg(application_id)
  AND created_at >= sqlc.arg(created_from)
  AND created_at < sqlc.arg(created_to)
ORDER BY created_at DESC, id DESC;

-- name: ListEmailsByApplicationAndRecipient :many
SELECT DISTINCT e.id, e.application_id, e.template_id, e.template_version_id,
       e.sender_name, e.sender_email, e.subject, e.html_body, e.text_body,
       e.message_metadata, e.priority, e.status, e.scheduled_at,
       e.idempotency_key, e.created_at, e.updated_at, e.sent_at, e.completed_at,
       e.processing_started_at, e.lease_owner, e.lease_expires_at,
       e.next_retry_at, e.retry_count
FROM email_messages e
JOIN email_recipients r ON r.email_id = e.id
WHERE e.application_id = sqlc.arg(application_id)
  AND r.email_address = sqlc.arg(recipient_email)
ORDER BY e.created_at DESC, e.id DESC;

-- name: UpdateEmailStatus :execrows
UPDATE email_messages
SET status = sqlc.arg(status),
    updated_at = now(),
    sent_at = CASE WHEN sqlc.arg(status) IN ('sent', 'delivered') THEN COALESCE(sent_at, now()) ELSE sent_at END,
    completed_at = CASE WHEN sqlc.arg(status) IN ('delivered', 'failed', 'cancelled') THEN COALESCE(completed_at, now()) ELSE completed_at END,
    lease_owner = CASE WHEN sqlc.arg(status) = 'processing' THEN lease_owner ELSE NULL END,
    lease_expires_at = CASE WHEN sqlc.arg(status) = 'processing' THEN lease_expires_at ELSE NULL END
WHERE id = sqlc.arg(id)
  AND application_id = sqlc.arg(application_id);

-- name: CancelEmailIfStatus :execrows
UPDATE email_messages
SET status = 'cancelled',
    updated_at = now(),
    completed_at = COALESCE(completed_at, now()),
    processing_started_at = NULL,
    lease_owner = NULL,
    lease_expires_at = NULL,
    next_retry_at = NULL
WHERE id = sqlc.arg(id)
  AND application_id = sqlc.arg(application_id)
  AND status = sqlc.arg(expected_status)
  AND status IN ('draft', 'queued', 'retry_scheduled');

-- name: UpdateEmailScheduledAt :execrows
UPDATE email_messages
SET scheduled_at = sqlc.arg(scheduled_at),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND application_id = sqlc.arg(application_id);

-- name: CountEmailsByStatus :many
SELECT status, COUNT(*)::bigint AS email_count
FROM email_messages
WHERE application_id = sqlc.arg(application_id)
GROUP BY status
ORDER BY status;

-- name: GetEmailDetailsWithRecipients :one
SELECT e.id, e.application_id, e.template_id, e.template_version_id,
       e.sender_name, e.sender_email, e.subject, e.html_body, e.text_body,
       e.message_metadata, e.priority, e.status, e.scheduled_at,
       e.idempotency_key, e.created_at, e.updated_at, e.sent_at, e.completed_at,
       e.processing_started_at, e.lease_owner, e.lease_expires_at,
       e.next_retry_at, e.retry_count,
       COALESCE(
           json_agg(
               json_build_object(
                   'id', r.id,
                   'recipient_type', r.recipient_type,
                   'email_address', r.email_address,
                   'display_name', r.display_name,
                   'status', r.status,
                   'provider_message_id', r.provider_message_id,
                   'error_message', r.error_message,
                   'delivered_at', r.delivered_at
               )
               ORDER BY r.recipient_type, r.email_address
           ) FILTER (WHERE r.id IS NOT NULL),
           '[]'::json
       )::jsonb AS recipients
FROM email_messages e
LEFT JOIN email_recipients r ON r.email_id = e.id
WHERE e.id = sqlc.arg(id)
  AND e.application_id = sqlc.arg(application_id)
GROUP BY e.id;

-- name: ListRecentEmailHistory :many
SELECT id, application_id, template_id, template_version_id, sender_name,
       sender_email, subject, html_body, text_body, message_metadata,
       priority, status, scheduled_at, idempotency_key, created_at, updated_at,
       sent_at, completed_at, processing_started_at, lease_owner,
       lease_expires_at, next_retry_at, retry_count
FROM email_messages
WHERE application_id = sqlc.arg(application_id)
  AND created_at >= sqlc.arg(since)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_count);

-- name: ClaimPendingEmails :many
WITH candidates AS (
    SELECT id
    FROM email_messages
    WHERE (
            (status = 'queued' AND scheduled_at <= now())
            OR (status = 'retry_scheduled'
                AND next_retry_at IS NOT NULL
                AND next_retry_at <= now())
          )
      AND (lease_expires_at IS NULL OR lease_expires_at <= now())
    ORDER BY priority DESC, scheduled_at, created_at, id
    LIMIT sqlc.arg(limit_count)
    FOR UPDATE SKIP LOCKED
)
UPDATE email_messages e
SET status = 'processing',
    processing_started_at = now(),
    lease_owner = sqlc.arg(lease_owner),
    lease_expires_at = now() + (sqlc.arg(lease_seconds)::integer * interval '1 second'),
    updated_at = now()
FROM candidates c
WHERE e.id = c.id
RETURNING e.id, e.application_id, e.template_id, e.template_version_id,
          e.sender_name, e.sender_email, e.subject, e.html_body, e.text_body,
          e.message_metadata, e.priority, e.status, e.scheduled_at,
          e.idempotency_key, e.created_at, e.updated_at, e.sent_at,
          e.completed_at, e.processing_started_at, e.lease_owner,
          e.lease_expires_at, e.next_retry_at, e.retry_count;

-- name: RecoverExpiredEmailLeases :exec
UPDATE email_messages
SET status = 'retry_scheduled',
    next_retry_at = now(),
    lease_owner = NULL,
    lease_expires_at = NULL,
    processing_started_at = NULL,
    updated_at = now()
WHERE status = 'processing'
  AND lease_expires_at IS NOT NULL
  AND lease_expires_at <= now();

-- name: CompleteEmailProcessing :exec
UPDATE email_messages
SET status = sqlc.arg(status),
    completed_at = CASE WHEN sqlc.arg(status) IN ('delivered', 'failed', 'cancelled')
                        THEN now() ELSE completed_at END,
    lease_owner = NULL,
    lease_expires_at = NULL,
    processing_started_at = NULL,
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND application_id = sqlc.arg(application_id)
  AND status = 'processing'
  AND lease_owner = sqlc.arg(lease_owner);

-- name: ScheduleEmailRetry :exec
UPDATE email_messages
SET status = 'retry_scheduled',
    next_retry_at = sqlc.arg(next_retry_at),
    retry_count = retry_count + 1,
    lease_owner = NULL,
    lease_expires_at = NULL,
    processing_started_at = NULL,
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND application_id = sqlc.arg(application_id)
  AND status = 'processing';
