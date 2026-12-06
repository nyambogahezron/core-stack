# SMS Service Architecture

## Overview

Centralizes transactional and promotional SMS delivery.

## Responsibilities

SMS requests, provider integration, sender configuration, delivery reports, retries,
tracking, and application usage records.

## Internal architecture

Use the standard API and worker structure. Domain rules must not depend on provider SDKs.

## API design

Proposed `/v1/` endpoints cover send requests and delivery reporting. Contracts require review.

## Data ownership

Own send requests, provider metadata, delivery status, retries, and usage records.

## External dependencies

PostgreSQL, RabbitMQ, SMS provider APIs, and usage reporting interfaces.

## Error handling and testing

Distinguish validation, provider outage, permanent rejection, and opt-out state.
Test duplicate sends and idempotency.

## Deployment

Keep delivery workers separable from management API capacity.
