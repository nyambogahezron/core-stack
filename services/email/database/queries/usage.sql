-- name: CountEmailsByApplicationAndDateRange :one
SELECT COUNT(*)::bigint AS email_count
FROM email_messages
WHERE application_id = sqlc.arg(application_id)
  AND created_at >= sqlc.arg(created_from)
  AND created_at < sqlc.arg(created_to);

-- name: AggregateEmailVolumeByDay :many
SELECT created_at::date AS usage_date,
       COUNT(*)::bigint AS total_count,
       COUNT(*) FILTER (WHERE status IN ('sent', 'delivered'))::bigint AS successful_count,
       COUNT(*) FILTER (WHERE status = 'failed')::bigint AS failed_count,
       COUNT(*) FILTER (WHERE status IN ('draft', 'queued', 'processing', 'retry_scheduled'))::bigint AS pending_count
FROM email_messages
WHERE application_id = sqlc.arg(application_id)
  AND created_at >= sqlc.arg(created_from)
  AND created_at < sqlc.arg(created_to)
GROUP BY created_at::date
ORDER BY usage_date;

-- name: AggregateEmailStatusVolume :one
SELECT COUNT(*)::bigint AS total_count,
       COUNT(*) FILTER (WHERE status IN ('sent', 'delivered'))::bigint AS successful_count,
       COUNT(*) FILTER (WHERE status = 'failed')::bigint AS failed_count,
       COUNT(*) FILTER (WHERE status IN ('draft', 'queued', 'processing', 'retry_scheduled'))::bigint AS pending_count
FROM email_messages
WHERE application_id = sqlc.arg(application_id)
  AND created_at >= sqlc.arg(created_from)
  AND created_at < sqlc.arg(created_to);

-- name: UpsertEmailUsageDaily :exec
INSERT INTO email_usage_daily (
    application_id, usage_date, total_count, successful_count,
    failed_count, pending_count, updated_at
) VALUES (
    sqlc.arg(application_id),
    sqlc.arg(usage_date),
    sqlc.arg(total_count),
    sqlc.arg(successful_count),
    sqlc.arg(failed_count),
    sqlc.arg(pending_count),
    now()
)
ON CONFLICT (application_id, usage_date) DO UPDATE
SET total_count = EXCLUDED.total_count,
    successful_count = EXCLUDED.successful_count,
    failed_count = EXCLUDED.failed_count,
    pending_count = EXCLUDED.pending_count,
    updated_at = now();
