# 0002 — REST and RabbitMQ Communication

- Status: accepted
- Date: 2026-12-07

## Context

The platform needs both immediate API operations and asynchronous background workflows.

## Decision

Use versioned REST APIs for synchronous operations and RabbitMQ for asynchronous work.

## Alternatives considered

- REST only
- gRPC and RabbitMQ
- RabbitMQ only

## Consequences

Developers must document contracts and idempotency for both communication styles.
