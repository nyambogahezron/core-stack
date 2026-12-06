# Email Service Architecture

## Overview

The Email Service owns centralized transactional email delivery and template lifecycle.

## Responsibilities

Delivery requests, template lookup, provider selection, retries, delivery state,
application template scoping, attachments, and delivery history.

## Features

Transactional email, HTML templates, welcome and verification email flows, password reset,
attachments, provider integrations, background processing, retry policies, and reporting.

## Internal architecture

- `cmd/api`: API process entry point.
- `cmd/worker`: asynchronous delivery process entry point.
- `internal/config`: validated service configuration.
- `internal/domain`: email rules and provider-independent types.
- `internal/application`: use cases and orchestration.
- `internal/infrastructure`: PostgreSQL, RabbitMQ, provider, storage, and cache adapters.
- `internal/transport`: HTTP/API mapping only.
- `internal/workers`: provider-independent delivery worker orchestration.
- `migrations`: Email Service-owned schema migrations.
- `api`: proposed API specifications.
- `templates`: reusable template assets.
- `tests`: integration and contract tests.

## API design expectations

All external routes remain proposals. Initial paths should use `/v1/`, standard methods,
stable JSON errors, validation, pagination, authentication, and idempotency for
delivery requests. Contracts require review before implementation.

## Data ownership

Own templates, provider configuration metadata, delivery requests, statuses, logs,
and application-scoped email settings. Do not read another service's tables.

## External dependencies

PostgreSQL, RabbitMQ, Redis where explicitly justified, email providers, and object
storage only for attachments or larger template assets.

## Error handling

Separate invalid input from transient provider failure and permanent provider rejection.
Retry-safe operations must tolerate duplicate delivery messages.

## Testing

Unit-test template and delivery domain rules, integration-test PostgreSQL and RabbitMQ,
contract-test provider abstractions, and isolate test state.

## Deployment

Deploy API and worker processes independently after implementation. Scale workers by
queue depth and API processes by request load.

## Future improvements

Template localization, provider routing, sender reputation controls, and pluggable
attachment handling require separate design review.
