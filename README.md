# CallStack

CallStack is an educational, reusable backend infrastructure platform for centralized
capabilities shared across applications. It is organized as a Go monorepo containing
independently deployable services, platform management components, infrastructure
scaffolding, and documentation.

> This repository establishes the engineering foundation only. Application behavior,
> API implementations, database schemas, and workers will be implemented incrementally.

## Vision

Applications should consume stable backend capabilities instead of independently
reimplementing email, notifications, file storage, webhooks, SMS, auditing, scheduling,
document generation, and analytics. CallStack is designed to remain understandable and
operable for a single developer while preserving clear boundaries for future growth.

## Planned capabilities

- Transactional email and delivery management
- Application, web push, and mobile notifications
- Centralized file and object storage
- Webhook registration and signed delivery
- Transactional and promotional SMS
- Centralized audit event records
- Scheduled and recurring background jobs
- Reusable PDF and document generation
- Application event collection and usage analytics
- Applications, tenants, API keys, quotas, and usage management

## Technology baseline

| Area | Technology |
|---|---|
| Backend | Go |
| API style | REST with OpenAPI |
| Primary database | PostgreSQL |
| Cache | Redis |
| Message broker | RabbitMQ |
| Object storage | S3-compatible storage / MinIO |
| Containers | Docker |
| Local orchestration | Docker Compose |
| Proxy | Caddy or Traefik |
| Metrics | Prometheus |
| Dashboards | Grafana |
| Tracing | OpenTelemetry |
| CI/CD | GitHub Actions |

Kubernetes is not part of the initial scope. Future infrastructure may adopt it only
after documenting the operational need.

## Repository structure

```text
services/       Independently deployable domain services
platform/       API gateway and ecosystem management components
dashboard/      Reserved for a future developer dashboard
packages/       Shared technical libraries only
infrastructure/ Docker, database, broker, storage, monitoring, logging, and proxy scaffolding
deployments/    Environment-specific deployment configuration
scripts/        Developer and operational helper scripts
docs/           Architecture, API, development, deployment, and security documentation
.github/        Repository workflows and GitHub templates
```

Each Go service and platform component has its own module and Dockerfile. The
repository-level `go.work` file supports local cross-module development. Shared
directories must not contain domain business logic.

## Development prerequisites

- Go 1.22 or newer
- Docker and Docker Compose
- Git and GitHub CLI
- Make

See [local setup](docs/development/setup.md), [coding standards](docs/development/go-coding.md),
and [local workflow](docs/development/local-workflow.md).

## Documentation

- [Architecture overview](docs/architecture/overview.md)
- [Microservices architecture](docs/architecture/microservices.md)
- [Communication](docs/architecture/communication.md)
- [Data ownership](docs/architecture/data-ownership.md)
- [Multi-tenancy](docs/architecture/multi-tenancy.md)
- [Security](docs/architecture/security.md)
- [Infrastructure documentation](docs/infrastructure/)
- [Development conventions](docs/development/)
- [Architecture decisions](docs/decisions/)

## Working with this repository

1. Read the architecture and service documentation before implementation.
2. Keep domain boundaries and service data ownership explicit.
3. Create tests before or alongside implementation.
4. Use Conventional Commits and the pull request checklist.
5. Do not commit secrets or credentials.

## Repository boundaries

The repository intentionally contains no implementation code for application services.
The scaffold does not define finalized API contracts or database schemas. Proposed contracts
must be reviewed and approved before implementation.