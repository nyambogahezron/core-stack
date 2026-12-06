# 0003 — Initial Technology Stack

- Status: accepted
- Date: 2026-12-07

## Context

The project has an established educational scope and needs a consistent baseline.

## Decision

Use Go, PostgreSQL, Redis, RabbitMQ, S3-compatible storage, Docker Compose,
Prometheus, Grafana, OpenTelemetry, GitHub Actions, and Caddy or Traefik.

## Alternatives considered

- Kubernetes from the beginning
- Additional application frameworks and infrastructure tools

## Consequences

The initial stack is manageable locally while still supporting future separation.
Technology additions require documentation and justification.
