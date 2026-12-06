# Communication

## Synchronous REST

REST is used for requests that need an immediate and authoritative result. Every API starts
under `/v1/`, uses standard HTTP verbs and status codes, and returns consistent JSON.
The API gateway is the preferred external entry point. Inter-service calls require defined
timeouts, retries, cancellation, and circuit-breaking expectations.

## Asynchronous RabbitMQ

RabbitMQ is used for work that can be accepted, queued, retried, or processed independently.
Examples include email delivery, notification fanout, webhooks, document generation,
scheduled jobs, and audit ingestion.

```mermaid
flowchart LR
    Producer --> Exchange
    Exchange --> QueueA
    Exchange --> QueueB
    QueueA --> ConsumerA
    QueueB --> ConsumerB
```

Event names and payload contracts will use a documented schema registry convention before
implementation. Consumers must tolerate duplicate delivery and write side effects
idempotently.
