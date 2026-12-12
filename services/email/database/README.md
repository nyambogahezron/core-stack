# Email Service Database

The Email Service owns its PostgreSQL schema. `init_schema.sql` is the canonical
SQLC schema, while versioned migration files under `database/migrations/` are the
deployment history. The initial migration represents the schema at migration
version 1. Keep schema changes in new migrations and update `init_schema.sql` in
the same change so SQLC continues to validate against the current schema.

## Migrations

Migrations use `golang-migrate` v4 through the service's `database/migrate`
command.
Migration assets are embedded in the binary; the command uses the versioned SQL
files and records the applied version in `schema_migrations`. Migrations follow
the zero-padded `<version>_<description>.up.sql` and
`<version>_<description>.down.sql` naming convention.

The initial migration creates the schema objects in dependency order. Its down
migration drops only Email Service tables in reverse dependency order. It
intentionally does not drop `pgcrypto`: extensions can be shared or may have
existed before this service, so removing one could affect unrelated schemas.
The database role needs permission to use `pgcrypto`, and may need elevated
permission to create the extension if it is not already installed. A DBA can
provision the extension separately when the application role cannot create it.

Run commands from `services/email` with Go installed and
`CALLSTACK_EMAIL_DATABASE_URL` set:

```sh
# Apply all pending migrations.
go run ./database/migrate up

# Roll back the most recently applied migration.
go run ./database/migrate down-one

# Check current version and dirty state.
go run ./database/migrate version

# Roll back all migrations. Destructive: only use on disposable/local databases.
go run ./database/migrate down-all

# Recovery only: force a known version after investigating a dirty/stale state.
go run ./database/migrate force-version 1
```

`down-all` removes this service's tables and data. Do not run it against a
production or shared database. `force-version` changes migration metadata without
running SQL; use it only after confirming the actual schema state and documenting
why the metadata is incorrect. A failed migration can leave a dirty version.
Inspect the migration logs and database state before manually recovering it; do
not assume an automatic rollback happened.

Create the next migration with a unique, incremented version, for example:

```text
database/migrations/000002_add_example.up.sql
database/migrations/000002_add_example.down.sql
```

Add reversible changes only to objects owned by this service, update
`database/init_schema.sql` to the final schema, and run SQLC validation and
generation. The migration assets are embedded at compile time, so `embed.go`
includes newly added SQL files matching `*.sql`.

## Database connection pool

`database.NewPool(ctx, config)` creates and pings a `pgx/v5` pool before returning
it. `database.NewPoolFromEnv(ctx)` loads the service-prefixed environment
variables and has the same readiness behavior. Both the API and worker can create
their own pool at startup, pass it explicitly to SQLC via `db.New(pool)`, and
call `pool.Close()` during graceful shutdown. No package-global pool is used.

| Variable | Default | Description |
| --- | --- | --- |
| `CALLSTACK_EMAIL_DATABASE_URL` | required | PostgreSQL URL; keep credentials in deployment secrets, not source |
| `CALLSTACK_EMAIL_DB_MAX_CONNECTIONS` | `20` | Maximum pool connections |
| `CALLSTACK_EMAIL_DB_MIN_CONNECTIONS` | `2` | Minimum pool connections; must not exceed the maximum |
| `CALLSTACK_EMAIL_DB_MAX_CONN_LIFETIME` | `1h` | Maximum lifetime per connection |
| `CALLSTACK_EMAIL_DB_MAX_CONN_IDLE_TIME` | `30m` | Maximum idle duration per connection |
| `CALLSTACK_EMAIL_DB_CONNECT_TIMEOUT` | `5s` | Startup connect/ping timeout and pgx connection timeout |
| `CALLSTACK_EMAIL_DB_HEALTH_CHECK_PERIOD` | `1m` | pgxpool's idle connection health-check interval |

Pool values are validated at startup and durations use Go syntax such as `45s`
or `2h`. The connection URL is never included directly in application-generated
configuration errors. Callers should use a bounded startup context and close the
pool on shutdown.

Example initialization for either process:

```go
pool, err := database.NewPoolFromEnv(startupCtx)
if err != nil {
    return err
}
defer pool.Close()

queries := db.New(pool)
```

The generated SQLC `DBTX` interface is implemented by `*pgxpool.Pool`, so no
additional repository or adapter layer is needed. A future process should own
its own pool, not share a global pool across API and worker binaries.

## Repository layer

The domain contracts and persistence-neutral entities are in
`internal/domain`. PostgreSQL implementations live in
`internal/infrastructure/persistence/postgres` and map domain values to the
generated SQLC types. The domain package does not import pgx or SQLC. Application
code should depend on domain repository interfaces and receive their
implementations explicitly.

Application use cases, dependency injection, idempotency, template handling,
and status transitions are documented in the [Email Service README](../README.md).

For example, an application service can depend only on the domain contract:

```go
func FindEmail(
    ctx context.Context,
    emails domain.EmailRepository,
    applicationID, emailID domain.ID,
) (domain.Email, error) {
    return emails.Get(ctx, applicationID, emailID)
}
```

`postgres.NewRepositories(pool)` returns the repository set for ordinary
operations. Create a transactor with `postgres.NewTransactor(pool)`, then call
`WithinTransaction(ctx, fn)` to create a transaction-scoped unit of work whose
repositories all use the same `pgx.Tx`.
Use that unit of work for operations that must commit together, such as creating
an email with recipients or adding a template version. Template version creation
requires the unit-of-work transaction; it locks the template row, inserts the
next version, and updates `current_version` atomically.

Repository errors wrap domain sentinels (`domain.ErrNotFound`,
`domain.ErrConflict`, `domain.ErrInvalidData`, and `domain.ErrPersistence`) while
retaining PostgreSQL causes for `errors.Is`/`errors.As`. Cancellation and deadline
errors remain discoverable. Mutations and lookups include the owning application
ID; recipient, attachment, attempt, and event inserts enforce ownership in SQL.
Shared provider configurations may be read by applications but application-scoped
updates cannot modify shared configuration.

Tests can be run with `go test ./...` from `services/email`. Repository
integration tests are skipped unless `CALLSTACK_EMAIL_TEST_DATABASE_URL` points
to a disposable PostgreSQL database. The suite creates and drops a uniquely
named temporary schema in that database; do not point it at a shared or
production database. The role needs permission to create schemas and use
`pgcrypto`.

## SQLC

SQLC v2 is configured in `sqlc.yaml` to use PostgreSQL, schema
`database/init_schema.sql`, queries in `database/queries`, package `db`, output
`database/sqlc`, and driver `pgx/v5`. Generate code from `services/email` with:

```sh
sqlc vet -f sqlc.yaml
sqlc generate -f sqlc.yaml
```

Generated files are committed when code generation is introduced into the
service implementation; do not hand-edit them.

## Common errors

- **Connection refused / timeout:** verify host, port, network access, and that
  PostgreSQL is accepting connections. Increase the timeout only where startup
  conditions warrant it.
- **Authentication failed:** verify the deployment secret and PostgreSQL role;
  never paste the credential into logs or source.
- **Permission denied for `pgcrypto`:** have an administrator provision the
  extension or grant the migration role the required permission.
- **Dirty migration version:** inspect `schema_migrations` and the actual
  database objects, then recover deliberately. `force-version` does not apply or
  reverse SQL.
- **No change:** the database is already at the latest migration version.
