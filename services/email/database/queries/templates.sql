-- name: CreateEmailTemplate :one
INSERT INTO email_templates (
    application_id, name, key, active, current_version
) VALUES (
    sqlc.arg(application_id),
    sqlc.arg(name),
    sqlc.arg(key),
    COALESCE(sqlc.narg(active), TRUE),
    1
)
RETURNING id, application_id, name, key, active, current_version, created_at, updated_at;

-- name: CreateEmailTemplateVersion :one
INSERT INTO email_template_versions (
    template_id, version, subject_template, html_template, text_template,
    variable_definitions
)
SELECT t.id AS template_id,
       sqlc.arg(version) AS version,
       sqlc.arg(subject_template) AS subject_template,
       sqlc.narg(html_template) AS html_template,
       sqlc.narg(text_template) AS text_template,
       COALESCE(sqlc.narg(variable_definitions), '{}'::jsonb) AS variable_definitions
FROM email_templates t
WHERE t.id = sqlc.arg(template_id)
  AND t.application_id = sqlc.arg(application_id)
RETURNING id, template_id, version, subject_template, html_template,
          text_template, variable_definitions, created_at;

-- name: GetEmailTemplateForUpdate :one
SELECT id, application_id, name, key, active, current_version, created_at, updated_at
FROM email_templates
WHERE id = sqlc.arg(id)
  AND application_id = sqlc.arg(application_id)
FOR UPDATE;

-- name: GetEmailTemplateByID :one
SELECT id, application_id, name, key, active, current_version, created_at, updated_at
FROM email_templates
WHERE id = sqlc.arg(id)
  AND application_id = sqlc.arg(application_id);

-- name: GetEmailTemplateByKey :one
SELECT id, application_id, name, key, active, current_version, created_at, updated_at
FROM email_templates
WHERE application_id = sqlc.arg(application_id)
  AND key = sqlc.arg(key);

-- name: ListEmailTemplates :many
SELECT id, application_id, name, key, active, current_version, created_at, updated_at
FROM email_templates
WHERE application_id = sqlc.arg(application_id)
ORDER BY name, key;

-- name: UpdateEmailTemplate :execrows
UPDATE email_templates
SET name = COALESCE(sqlc.narg(name), name),
    active = COALESCE(sqlc.narg(active), active),
    current_version = COALESCE(sqlc.narg(current_version), current_version),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND application_id = sqlc.arg(application_id);

-- name: SetEmailTemplateActive :execrows
UPDATE email_templates
SET active = sqlc.arg(active),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND application_id = sqlc.arg(application_id);

-- name: GetEmailTemplateVersion :one
SELECT v.id, v.template_id, v.version, v.subject_template, v.html_template,
       v.text_template, v.variable_definitions, v.created_at
FROM email_template_versions v
JOIN email_templates t ON t.id = v.template_id
WHERE v.template_id = sqlc.arg(template_id)
  AND v.version = sqlc.arg(version)
  AND t.application_id = sqlc.arg(application_id);
