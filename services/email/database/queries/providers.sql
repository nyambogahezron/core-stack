-- name: CreateProviderConfig :one
INSERT INTO provider_configs (
    application_id, name, provider_type, config_metadata,
    secret_reference, active, is_default
) VALUES (
    sqlc.narg(application_id),
    sqlc.arg(name),
    sqlc.arg(provider_type),
    COALESCE(sqlc.narg(config_metadata), '{}'::jsonb),
    sqlc.narg(secret_reference),
    COALESCE(sqlc.narg(active), TRUE),
    COALESCE(sqlc.narg(is_default), FALSE)
)
RETURNING id, application_id, name, provider_type, config_metadata,
          secret_reference, active, is_default, created_at, updated_at;

-- name: GetProviderConfigByID :one
SELECT id, application_id, name, provider_type, config_metadata,
       secret_reference, active, is_default, created_at, updated_at
FROM provider_configs
WHERE id = sqlc.arg(id)
  AND (application_id = sqlc.arg(application_id) OR application_id IS NULL);

-- name: ListActiveProviderConfigs :many
SELECT id, application_id, name, provider_type, config_metadata,
       secret_reference, active, is_default, created_at, updated_at
FROM provider_configs
WHERE active = TRUE
  AND (application_id = sqlc.arg(application_id) OR application_id IS NULL)
ORDER BY is_default DESC, name;

-- name: GetDefaultProviderConfig :one
SELECT id, application_id, name, provider_type, config_metadata,
       secret_reference, active, is_default, created_at, updated_at
FROM provider_configs
WHERE application_id = sqlc.arg(application_id)
  AND is_default = TRUE
  AND active = TRUE;

-- name: UpdateProviderConfigMetadata :exec
UPDATE provider_configs
SET config_metadata = sqlc.arg(config_metadata),
    secret_reference = COALESCE(sqlc.narg(secret_reference), secret_reference),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND (application_id = sqlc.arg(application_id) OR application_id IS NULL);

-- name: SetProviderConfigActive :exec
UPDATE provider_configs
SET active = sqlc.arg(active),
    is_default = CASE WHEN sqlc.arg(active) = FALSE THEN FALSE ELSE is_default END,
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND application_id = sqlc.arg(application_id);
