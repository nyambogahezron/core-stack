# Webhook Service Architecture

## Overview

Centralizes webhook endpoint registration, subscriptions, signing, dispatch, retries,
and delivery history.

## Responsibilities

Endpoint and subscription management, event dispatch, request signing, signature verification,
delivery logs, retries, and failed delivery management.

## Internal architecture

Separate endpoint/domain rules, use-case orchestration, HTTP adapters, RabbitMQ event
consumers/producers, PostgreSQL access, and HTTP dispatch adapters.

## API design

Proposed `/v1/` endpoints manage subscriptions and expose delivery history. Event contracts
remain proposals requiring schema review.

## Data ownership

Own endpoints, secrets metadata, subscriptions, delivery attempts, and failure state.

## External dependencies

PostgreSQL, RabbitMQ, application event sources through APIs or events, and arbitrary
customer HTTPS endpoints.

## Error handling and testing

Use bounded dispatch, exponential retry, dead-letter or durable failure records,
idempotency keys, and HMAC-style signing. Test duplicate events and endpoint failures.

## Deployment

Dispatch workers may scale independently from management APIs.
