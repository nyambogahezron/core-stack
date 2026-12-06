# Architecture Overview

CallStack is a modular backend platform. Each deployable unit owns a bounded
responsibility and keeps its data private. The initial deployment may share physical
PostgreSQL, Redis, RabbitMQ, or Docker Compose infrastructure, but ownership remains logical.

```mermaid
flowchart LR
    Client[Applications / Developer Dashboard] --> Gateway[API Gateway]
    Gateway --> Mgmt[Platform Management]
    Gateway --> Services[Domain Services]
    Services --> PG[(PostgreSQL)]
    Services --> Redis[(Redis)]
    Services --> MQ[(RabbitMQ)]
    Services --> Storage[(S3 / MinIO)]
    Services --> Telemetry[OpenTelemetry / Prometheus]
```

## Boundaries

- Services expose APIs or asynchronous contracts.
- Services do not query another service's database.
- Transport code parses and maps external requests; it does not implement business rules.
- Domain code does not import PostgreSQL, RabbitMQ, HTTP, or provider SDK types.
- Infrastructure adapters implement application-defined interfaces.
- Shared packages contain technical concerns only, never domain behavior.

## Initial services

Email, notification, file, webhook, SMS, audit, scheduler, PDF, and analytics services
are independently built and deployed. Platform components manage applications, tenants,
API keys, and usage.
