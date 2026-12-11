-- name: CreateDeliveryAttempt :one
INSERT INTO delivery_attempts (
    email_id, provider_config_id, attempt_number, status,
    provider_message_id, provider_response_code, provider_response_details,
    error_classification, error_message, attempt_at, next_retry_at
) VALUES (
    sqlc.arg(email_id),
    sqlc.narg(provider_config_id),
    sqlc.arg(attempt_number),
    COALESCE(sqlc.narg(status), 'queued'),
    sqlc.narg(provider_message_id),
    sqlc.narg(provider_response_code),
    COALESCE(sqlc.narg(provider_response_details), '{}'::jsonb),
    sqlc.narg(error_classification),
    sqlc.narg(error_message),
    COALESCE(sqlc.narg(attempt_at), now()),
    sqlc.narg(next_retry_at)
)
RETURNING id, email_id, provider_config_id, attempt_number, status,
          provider_message_id, provider_response_code, provider_response_details,
          error_classification, error_message, attempt_at, completed_at,
          next_retry_at;

-- name: CreateDeliveryAttemptForApplication :one
INSERT INTO delivery_attempts (
    email_id, provider_config_id, attempt_number, status,
    provider_message_id, provider_response_code, provider_response_details,
    error_classification, error_message, attempt_at, next_retry_at
)
SELECT e.id AS email_id,
       sqlc.narg(provider_config_id) AS provider_config_id,
       sqlc.arg(attempt_number) AS attempt_number,
       COALESCE(sqlc.narg(status), 'queued') AS status,
       sqlc.narg(provider_message_id) AS provider_message_id,
       sqlc.narg(provider_response_code) AS provider_response_code,
       COALESCE(sqlc.narg(provider_response_details), '{}'::jsonb) AS provider_response_details,
       sqlc.narg(error_classification) AS error_classification,
       sqlc.narg(error_message) AS error_message,
       COALESCE(sqlc.narg(attempt_at), now()) AS attempt_at,
       sqlc.narg(next_retry_at) AS next_retry_at
FROM email_messages e
WHERE e.id = sqlc.arg(email_id)
  AND e.application_id = sqlc.arg(application_id)
  AND (
      sqlc.narg(provider_config_id)::uuid IS NULL
      OR EXISTS (
          SELECT 1
          FROM provider_configs p
          WHERE p.id = sqlc.narg(provider_config_id)
            AND (p.application_id = e.application_id OR p.application_id IS NULL)
      )
  )
RETURNING id, email_id, provider_config_id, attempt_number, status,
          provider_message_id, provider_response_code, provider_response_details,
          error_classification, error_message, attempt_at, completed_at,
          next_retry_at;

-- name: ListDeliveryAttempts :many
SELECT d.id, d.email_id, d.provider_config_id, d.attempt_number, d.status,
       d.provider_message_id, d.provider_response_code, d.provider_response_details,
       d.error_classification, d.error_message, d.attempt_at, d.completed_at,
       d.next_retry_at
FROM delivery_attempts d
JOIN email_messages e ON e.id = d.email_id
WHERE d.email_id = sqlc.arg(email_id)
  AND e.application_id = sqlc.arg(application_id)
ORDER BY d.attempt_number DESC;

-- name: GetLatestDeliveryAttempt :one
SELECT d.id, d.email_id, d.provider_config_id, d.attempt_number, d.status,
       d.provider_message_id, d.provider_response_code, d.provider_response_details,
       d.error_classification, d.error_message, d.attempt_at, d.completed_at,
       d.next_retry_at
FROM delivery_attempts d
JOIN email_messages e ON e.id = d.email_id
WHERE d.email_id = sqlc.arg(email_id)
  AND e.application_id = sqlc.arg(application_id)
ORDER BY d.attempt_number DESC
LIMIT 1;

-- name: UpdateDeliveryAttemptResult :execrows
UPDATE delivery_attempts d
SET status = sqlc.arg(status),
    provider_message_id = COALESCE(sqlc.narg(provider_message_id), d.provider_message_id),
    provider_response_code = sqlc.narg(provider_response_code),
    provider_response_details = COALESCE(sqlc.narg(provider_response_details), d.provider_response_details),
    error_classification = sqlc.narg(error_classification),
    error_message = sqlc.narg(error_message),
    completed_at = COALESCE(sqlc.narg(completed_at), now()),
    next_retry_at = sqlc.narg(next_retry_at)
FROM email_messages e
WHERE d.id = sqlc.arg(id)
  AND d.email_id = e.id
  AND e.application_id = sqlc.arg(application_id);

-- name: ListEmailsEligibleForRetry :many
SELECT e.id, e.application_id, e.template_id, e.template_version_id,
       e.sender_name, e.sender_email, e.subject, e.html_body, e.text_body,
       e.message_metadata, e.priority, e.status, e.scheduled_at,
       e.idempotency_key, e.created_at, e.updated_at, e.sent_at, e.completed_at,
       e.processing_started_at, e.lease_owner, e.lease_expires_at,
       e.next_retry_at, e.retry_count
FROM email_messages e
WHERE e.status = 'retry_scheduled'
  AND e.next_retry_at IS NOT NULL
  AND e.next_retry_at <= now()
ORDER BY e.next_retry_at, e.priority DESC
LIMIT sqlc.arg(limit_count);

-- name: ListEmailsEligibleForRetryByApplication :many
SELECT e.id, e.application_id, e.template_id, e.template_version_id,
       e.sender_name, e.sender_email, e.subject, e.html_body, e.text_body,
       e.message_metadata, e.priority, e.status, e.scheduled_at,
       e.idempotency_key, e.created_at, e.updated_at, e.sent_at, e.completed_at,
       e.processing_started_at, e.lease_owner, e.lease_expires_at,
       e.next_retry_at, e.retry_count
FROM email_messages e
WHERE e.application_id = sqlc.arg(application_id)
  AND e.status = 'retry_scheduled'
  AND e.next_retry_at IS NOT NULL
  AND e.next_retry_at <= now()
ORDER BY e.next_retry_at, e.priority DESC
LIMIT sqlc.arg(limit_count);

-- name: RecordDeliveryAttemptRetry :execrows
UPDATE delivery_attempts d
SET status = 'retry_scheduled',
    next_retry_at = sqlc.arg(next_retry_at),
    completed_at = COALESCE(d.completed_at, now())
FROM email_messages e
WHERE d.id = sqlc.arg(id)
  AND d.email_id = e.id
  AND e.application_id = sqlc.arg(application_id);
