# CallStack Email Service

The Email Service uses a simple flow: HTTP handlers in `internal/handler`
validate and translate requests, business logic in `internal/service` operates
on the models and repository interfaces in `internal/model`, and PostgreSQL
implementations live in `internal/repository`. This package does not send
email, select providers, or run background jobs.

## Application service

`service.NewService` receives small read interfaces, a transaction manager, and an
optional `TemplateRenderer`. Use `emailapp.AdaptTransactor` to adapt the
transaction abstraction exposed by the repository:

```go
import (
    emailapp "github.com/nyambogahezron/core-stack/services/email/internal/service"
    "github.com/nyambogahezron/core-stack/services/email/internal/repository"
)

repositories, err := repository.NewRepositories(pool)
if err != nil {
    return err
}
transactor, err := repository.NewTransactor(pool)
if err != nil {
    return err
}
transactions, err := emailapp.AdaptTransactor(transactor)
if err != nil {
    return err
}
service, err := emailapp.NewService(emailapp.Dependencies{
    Emails:       repositories.Emails(),
    Templates:    repositories.Templates(),
    Attachments:  repositories.Attachments(),
    Events:       repositories.Events(),
    Transactions: transactions,
    Renderer:     renderer, // Optional; required only for template-based email.
})
if err != nil {
    return err
}
```

The caller owns the PostgreSQL pool and must close it during shutdown. The
service has no global dependencies and does not import HTTP,
PostgreSQL, SQLC, or provider SDKs.

## HTTP transport

`internal/handler` adapts HTTP requests to the service. It
owns the JSON DTOs, UUID parsing/formatting, request validation, and safe
application-error responses; it does not access PostgreSQL or SQLC directly.
Create a handler with `handler.NewHandler(service, authenticator)` and
mount it on an `http.Server` from the process composition root. The caller
owns the service dependencies, authenticator, server, and pool lifecycle.

Every route requires one `Authorization: Bearer <token>` header. The injected
`Authenticator` must validate the credential and return an application-scoped
`Principal` with the permissions below. Invalid or revoked credentials should
return `handler.ErrUnauthenticated`; other authentication failures are
reported as a generic 503 response. Caller-supplied application IDs are not
accepted: the authenticated principal's application ID is used for all
operations. Principals with a tenant ID are rejected because the current email
schema and repository filters enforce application scope, not tenant scope.
Do not implement the authenticator by trusting an arbitrary forwarded identity
header.

| Method and path | Permission | Behavior |
| --- | --- | --- |
| `POST /v1/emails` | `email:send` | Create an email; accepts an optional `Idempotency-Key` header. |
| `GET /v1/emails` | `email:read` | List emails; supports `status`, `created_from`, `created_to`, `recipient`, `limit`, and `offset` query parameters. |
| `GET /v1/emails/{id}` | `email:read` | Retrieve an email and its recipients. |
| `GET /v1/emails/{id}/events` | `email:read` | Retrieve an email's lifecycle events, ordered newest first. |
| `POST /v1/emails/{id}/cancel` | `email:cancel` | Cancel an email when its current state permits it. |

JSON request bodies must use `Content-Type: application/json` and are limited to
1 MiB. Responses use JSON. Authentication failures, permissions, invalid
requests, missing resources, state conflicts, timeouts, and internal errors
have stable error codes and generic messages; raw service, database, and
authentication errors are not returned to callers.

The API-key management and gateway components do not currently expose a
credential-validation contract, so this package intentionally requires the
process composition root to inject a real authenticator. It does not provide a
placeholder authenticator or a standalone `cmd/api` bootstrap that would
accept unverified credentials. API startup can be wired once that trusted
integration is defined. The API transport does not perform email delivery;
worker processing remains separate.

## Creating an email

`Service.CreateEmail` validates the application ID, sender, recipients, content
or template selection, optional idempotency key, metadata, priority, schedule,
and attachment references. Direct content requires a subject and at least one
non-empty HTML or text body. A template key cannot be combined with direct
subject/body fields. Recipients are inserted as `pending`; a new message enters
`queued`, including one scheduled for later processing.

Email, recipients, attachment references, and initial `accepted`/`queued`
lifecycle events are written using the same transaction-scoped unit of work.
Any failed write aborts the transaction. No delivery is attempted by this use
case.

```mermaid
sequenceDiagram
    participant Caller
    participant Service as Email application service
    participant Reads as Scoped repositories
    participant Tx as Transaction manager
    participant DB as PostgreSQL / SQLC

    Caller->>Service: CreateEmail(command)
    Service->>Service: Validate and fingerprint request
    opt Idempotency key supplied
        Service->>Reads: Find existing email by application and key
        Reads->>DB: Scoped lookup and creation-event lookup
        DB-->>Service: Existing result or not found
    end
    opt Template key supplied
        Service->>Reads: Resolve active application template/version
        Reads->>DB: Scoped template and version lookup
        Service->>Service: Validate required variables and render
    end
    Service->>Tx: Begin transaction
    Tx->>DB: Insert queued email
    Tx->>DB: Insert recipients and attachment references
    Tx->>DB: Record accepted fingerprint and queued event
    Tx->>DB: Commit
    DB-->>Tx: Commit successful
    Tx-->>Service: Created result
    Service-->>Caller: Created result
```

## Idempotency

Idempotency keys are unique per application, enforced by the existing database
index. The service stores a versioned SHA-256 digest of the normalized create
command in the initial `accepted` event; it does not store the request body in the event.
Recipient and attachment ordering is normalized, the default priority is
normalized, and JSON metadata is canonicalized before hashing.

Repeating a key with the same digest returns the original email, recipients,
and attachment references with `CreateEmailResult.Replayed` set. Reusing the
key for different data returns `domain.ErrIdempotencyConflict`. Concurrent
creates are protected by the unique index; the losing request reads the
committed event after its transaction rolls back. Existing records without a
matching creation digest cannot be confirmed as identical and are treated as
an idempotency conflict.

## Templates

Template use is scoped by application ID. New template-based requests require
an active template and resolve its current version. Required variable
definitions use the JSON object form `{"name":{"required":true}}`; each
required key must be present and non-null in the supplied variables.

The service deliberately defines only a `TemplateRenderer` interface. It does
not implement a template engine. A caller must inject a renderer to use
templates; direct-content requests do not require one. Replays are resolved
before checking current template activity so a retry still returns the original
result after a template has been deactivated or updated.

## Status transitions and cancellation

The domain permits only these message transitions:

| Current status | Allowed next statuses |
| --- | --- |
| `draft` | `queued`, `cancelled` |
| `queued` | `processing`, `cancelled` |
| `processing` | `sent`, `failed`, `retry_scheduled` |
| `sent` | `delivered`, `failed` |
| `retry_scheduled` | `processing`, `cancelled` |
| `delivered`, `failed`, `cancelled` | none |

`Service.CancelEmail` uses the same transition rules. `sent` is not cancellable.
The cancellation query includes the expected current status and only permits
`draft`, `queued`, or `retry_scheduled`, so cancellation cannot overwrite a
concurrent worker claim. The status update and corresponding lifecycle event
share a transaction. Recipient-level delivery statuses are separate from
message status; the current schema has no recipient `cancelled` status.

## Errors and adding use cases

Service errors are discoverable with `errors.Is`, including
`domain.ErrInvalidEmail`, `domain.ErrEmailNotFound`,
`domain.ErrTemplateNotFound`, `domain.ErrTemplateInactive`,
`domain.ErrInvalidTemplateVariables`, `domain.ErrIdempotencyConflict`,
`domain.ErrInvalidEmailStatus`, `domain.ErrEmailStateConflict`, and
`domain.ErrApplicationMismatch`. Persistence causes remain wrapped for
diagnostics. The HTTP transport maps known domain errors to safe responses and
never serializes raw database or service errors.

For a new use case, add a command/result only if the workflow needs one, keep
the service method orchestration-focused, use application-scoped repository
methods, and perform multi-repository writes through the injected transaction
manager. Keep request/response DTOs with `internal/handler`.

## Validation

From `services/email`, run:

```sh
gofmt -w internal/handler/*.go internal/service/*.go internal/model/*.go internal/repository/*.go
go test ./...
go vet ./...
```

Repository integration tests use `CALLSTACK_EMAIL_TEST_DATABASE_URL` and are
skipped when it is unset. Point it only at a disposable development database;
see [database/README.md](./database/README.md) for migration and test setup.
