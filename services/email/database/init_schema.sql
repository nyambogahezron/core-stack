CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE email_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID NOT NULL,
    name TEXT NOT NULL,
    key TEXT NOT NULL,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    current_version INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT email_templates_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT email_templates_key_not_blank CHECK (btrim(key) <> ''),
    CONSTRAINT email_templates_current_version_positive CHECK (current_version >= 1),
    CONSTRAINT email_templates_app_key_unique UNIQUE (application_id, key),
    CONSTRAINT email_templates_id_application_unique UNIQUE (id, application_id)
);

CREATE TABLE email_template_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    template_id UUID NOT NULL REFERENCES email_templates(id) ON DELETE CASCADE,
    version INTEGER NOT NULL,
    subject_template TEXT NOT NULL,
    html_template TEXT,
    text_template TEXT,
    variable_definitions JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT email_template_versions_version_positive CHECK (version >= 1),
    CONSTRAINT email_template_versions_unique UNIQUE (template_id, version),
    CONSTRAINT email_template_versions_id_template_unique UNIQUE (template_id, id),
    CONSTRAINT email_template_versions_content_present CHECK (
        html_template IS NOT NULL OR text_template IS NOT NULL
    )
);

CREATE TABLE provider_configs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID,
    name TEXT NOT NULL,
    provider_type TEXT NOT NULL,
    config_metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    secret_reference TEXT,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT provider_configs_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT provider_configs_type_not_blank CHECK (btrim(provider_type) <> ''),
    CONSTRAINT provider_configs_shared_default_check CHECK (
        NOT (application_id IS NULL AND is_default)
    ),
    CONSTRAINT provider_configs_secret_reference_not_blank CHECK (
        secret_reference IS NULL OR btrim(secret_reference) <> ''
    )
);

CREATE UNIQUE INDEX provider_configs_app_default_uq
    ON provider_configs(application_id)
    WHERE is_default AND application_id IS NOT NULL;

CREATE UNIQUE INDEX provider_configs_app_name_uq
    ON provider_configs(application_id, name)
    WHERE application_id IS NOT NULL;

CREATE UNIQUE INDEX provider_configs_shared_name_uq
    ON provider_configs(name)
    WHERE application_id IS NULL;

CREATE TABLE email_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID NOT NULL,
    template_id UUID,
    template_version_id UUID,
    sender_name TEXT,
    sender_email TEXT NOT NULL,
    subject TEXT NOT NULL,
    html_body TEXT,
    text_body TEXT,
    message_metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    priority SMALLINT NOT NULL DEFAULT 3,
    status TEXT NOT NULL DEFAULT 'queued',
    scheduled_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    idempotency_key TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    sent_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    processing_started_at TIMESTAMPTZ,
    lease_owner TEXT,
    lease_expires_at TIMESTAMPTZ,
    next_retry_at TIMESTAMPTZ,
    retry_count INTEGER NOT NULL DEFAULT 0,
    CONSTRAINT email_messages_sender_email_not_blank CHECK (btrim(sender_email) <> ''),
    CONSTRAINT email_messages_priority_check CHECK (priority BETWEEN 1 AND 5),
    CONSTRAINT email_messages_status_check CHECK (status IN (
        'draft', 'queued', 'processing', 'sent', 'delivered', 'failed',
        'retry_scheduled', 'cancelled'
    )),
    CONSTRAINT email_messages_template_consistency CHECK (
        (template_id IS NULL AND template_version_id IS NULL)
        OR (template_id IS NOT NULL AND template_version_id IS NOT NULL)
    ),
    CONSTRAINT email_messages_id_application_unique UNIQUE (id, application_id),
    CONSTRAINT email_messages_template_fk
        FOREIGN KEY (template_id, application_id)
        REFERENCES email_templates(id, application_id) ON DELETE SET NULL,
    CONSTRAINT email_messages_template_version_fk
        FOREIGN KEY (template_id, template_version_id)
        REFERENCES email_template_versions(template_id, id) ON DELETE SET NULL,
    CONSTRAINT email_messages_timestamps_check CHECK (
        (sent_at IS NULL OR sent_at >= created_at)
        AND (completed_at IS NULL OR completed_at >= created_at)
    ),
    CONSTRAINT email_messages_retry_count_check CHECK (retry_count >= 0),
    CONSTRAINT email_messages_idempotency_key_not_blank CHECK (
        idempotency_key IS NULL OR btrim(idempotency_key) <> ''
    )
);

CREATE UNIQUE INDEX email_messages_app_idempotency_uq
    ON email_messages(application_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;

CREATE INDEX email_messages_app_created_idx
    ON email_messages(application_id, created_at DESC);

CREATE INDEX email_messages_app_status_created_idx
    ON email_messages(application_id, status, created_at DESC);

CREATE INDEX email_messages_worker_claim_idx
    ON email_messages(status, scheduled_at, priority DESC, created_at)
    WHERE status IN ('queued', 'retry_scheduled');

CREATE INDEX email_messages_retry_idx
    ON email_messages(next_retry_at)
    WHERE status = 'retry_scheduled';

CREATE INDEX email_messages_processing_lease_idx
    ON email_messages(lease_expires_at)
    WHERE status = 'processing';

CREATE TABLE email_recipients (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email_id UUID NOT NULL REFERENCES email_messages(id) ON DELETE CASCADE,
    recipient_type TEXT NOT NULL,
    email_address TEXT NOT NULL,
    display_name TEXT,
    status TEXT NOT NULL DEFAULT 'pending',
    provider_message_id TEXT,
    error_message TEXT,
    delivered_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT email_recipients_type_check CHECK (recipient_type IN ('to', 'cc', 'bcc')),
    CONSTRAINT email_recipients_status_check CHECK (status IN (
        'pending', 'queued', 'processing', 'sent', 'delivered', 'bounced', 'failed'
    )),
    CONSTRAINT email_recipients_address_not_blank CHECK (btrim(email_address) <> ''),
    CONSTRAINT email_recipients_unique UNIQUE (email_id, recipient_type, email_address)
);

CREATE INDEX email_recipients_email_idx ON email_recipients(email_id);
CREATE INDEX email_recipients_address_idx ON email_recipients(email_address);

CREATE TABLE delivery_attempts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email_id UUID NOT NULL REFERENCES email_messages(id) ON DELETE CASCADE,
    provider_config_id UUID REFERENCES provider_configs(id) ON DELETE SET NULL,
    attempt_number INTEGER NOT NULL,
    status TEXT NOT NULL,
    provider_message_id TEXT,
    provider_response_code TEXT,
    provider_response_details JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_classification TEXT,
    error_message TEXT,
    attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ,
    next_retry_at TIMESTAMPTZ,
    CONSTRAINT delivery_attempts_attempt_positive CHECK (attempt_number >= 1),
    CONSTRAINT delivery_attempts_status_check CHECK (status IN (
        'queued', 'processing', 'succeeded', 'failed', 'bounced', 'retry_scheduled'
    )),
    CONSTRAINT delivery_attempts_completion_check CHECK (
        completed_at IS NULL OR completed_at >= attempt_at
    ),
    CONSTRAINT delivery_attempts_unique UNIQUE (email_id, attempt_number)
);

CREATE INDEX delivery_attempts_email_attempt_idx
    ON delivery_attempts(email_id, attempt_number DESC);

CREATE INDEX delivery_attempts_next_retry_idx
    ON delivery_attempts(next_retry_at)
    WHERE status = 'retry_scheduled';

CREATE TABLE email_attachments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email_id UUID NOT NULL REFERENCES email_messages(id) ON DELETE CASCADE,
    file_id UUID NOT NULL,
    filename TEXT NOT NULL,
    mime_type TEXT,
    file_size_bytes BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT email_attachments_filename_not_blank CHECK (btrim(filename) <> ''),
    CONSTRAINT email_attachments_file_size_check CHECK (
        file_size_bytes IS NULL OR file_size_bytes >= 0
    )
);

CREATE INDEX email_attachments_email_idx ON email_attachments(email_id);

CREATE TABLE email_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email_id UUID NOT NULL REFERENCES email_messages(id) ON DELETE CASCADE,
    application_id UUID NOT NULL,
    event_type TEXT NOT NULL,
    event_data JSONB NOT NULL DEFAULT '{}'::jsonb,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT email_events_type_check CHECK (event_type IN (
        'accepted', 'queued', 'processing_started', 'provider_accepted',
        'delivered', 'bounced', 'failed', 'retry_scheduled', 'cancelled',
        'completed'
    )),
    CONSTRAINT email_events_email_application_fk
        FOREIGN KEY (email_id, application_id)
        REFERENCES email_messages(id, application_id) ON DELETE CASCADE
);

CREATE INDEX email_events_email_occurred_idx
    ON email_events(email_id, occurred_at DESC);

CREATE INDEX email_events_app_occurred_idx
    ON email_events(application_id, occurred_at DESC);

CREATE TABLE email_usage_daily (
    application_id UUID NOT NULL,
    usage_date DATE NOT NULL,
    total_count BIGINT NOT NULL DEFAULT 0,
    successful_count BIGINT NOT NULL DEFAULT 0,
    failed_count BIGINT NOT NULL DEFAULT 0,
    pending_count BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (application_id, usage_date),
    CONSTRAINT email_usage_daily_counts_check CHECK (
        total_count >= 0 AND successful_count >= 0
        AND failed_count >= 0 AND pending_count >= 0
    )
);
