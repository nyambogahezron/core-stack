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

- `cmd/api`: API process composition root; it must inject a trusted authenticator.
- `cmd/worker`: asynchronous delivery process entry point.
- `internal/handler`: HTTP routing, DTO conversion, request decoding, and safe errors.
- `internal/service`: email types, commands/results, business rules, SQLC calls,
  persistence mapping, and transaction orchestration.
- `internal/validation`: reusable input validation helpers.
- `database/sqlc`: generated PostgreSQL query code; do not edit generated files.
- `tests`: external unit/HTTP tests and SQLC-backed integration tests.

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

Deploy API and worker processes independently once a trusted authentication
integration is available. Scale workers by queue depth and API processes by
request load.

## Future improvements

Template localization, provider routing, sender reputation controls, and pluggable
attachment handling require separate design review.
