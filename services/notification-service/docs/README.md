# Notification Service Architecture

## Overview

Owns notification preferences, history, templates, scheduling, and delivery across channels.

## Responsibilities

In-app notifications, web/mobile push, preferences, templates, scheduled notifications,
provider abstraction, delivery state, and history.

## Internal architecture

Use `cmd/api` and `cmd/worker`, with domain and application logic kept separate from
PostgreSQL, RabbitMQ, Redis, push provider, and transport adapters.

## API design

Proposed `/v1/` resources include notification requests, preferences, templates, and history.
All contracts require implementation review.

## Data ownership

Own notification records, preferences, delivery state, schedules, and provider metadata.

## External dependencies

PostgreSQL, RabbitMQ, Redis as justified, push providers, and platform application data
through documented APIs rather than direct database access.

## Error handling and testing

Separate invalid recipients and channel configuration from provider failures. Test fanout,
retry, duplicate delivery, and tenant isolation.

## Deployment

API and worker entry points may scale independently. Queue and provider failure behavior
must be observable.
