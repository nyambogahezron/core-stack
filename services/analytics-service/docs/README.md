# Analytics Service Architecture

## Overview

Collects application events and provides usage aggregation and reporting.

## Responsibilities

Event ingestion, validation, application usage tracking, aggregation, and reporting.

## Internal architecture

Keep event schema/domain rules, use cases, ingestion transport, aggregation workers,
PostgreSQL, cache, and message broker adapters separate.

## API design

Proposed `/v1/` endpoints ingest events and expose approved aggregate reports.
Contracts require review.

## Data ownership

Own application event records and aggregate results.

## External dependencies

PostgreSQL, RabbitMQ, and Redis only if aggregation evidence supports caching.

## Error handling and testing

Reject invalid event schemas without leaking tenant data. Test duplicate events,
aggregation boundaries, and tenant isolation.

## Deployment

Separate ingestion and aggregation capacity as volume grows.
