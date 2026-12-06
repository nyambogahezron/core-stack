# System Design

The platform uses a service-oriented monorepo and a future API gateway. A request enters
through the gateway, is authenticated and scoped to an application and tenant, and then
uses synchronous APIs for current-state operations or RabbitMQ for workflows that should
continue after the request.

```mermaid
sequenceDiagram
    participant App
    participant Gateway
    participant Service
    participant DB
    participant Queue

    App->>Gateway: API request
    Gateway->>Gateway: Authenticate and authorize
    Gateway->>Service: Forward /v1 request
    Service->>DB: Read or write owned data
    Service->>Queue: Publish domain event
    Service-->>Gateway: Response
    Gateway-->>App: Stable response envelope
```

Each service should provide a health/readiness contract and emit metrics and traces.
Before implementation, service maintainers must document dependencies, failure modes,
timeouts, idempotency, and data retention.
