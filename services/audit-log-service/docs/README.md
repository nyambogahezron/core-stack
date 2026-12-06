# Audit Log Service Architecture

## Overview

Maintains central records of application and administrative activity.

## Responsibilities

Event ingestion, actor/resource/timestamp identification, immutable record append,
history retrieval, and retention policy enforcement.

## Internal architecture

Keep event validation and append use cases separate from transport, queue, and database adapters.

## API design

Proposed `/v1/` endpoints ingest events and retrieve tenant/application audit history.
Read and write contracts require review.

## Data ownership

Own audit event records and retention state. Other services publish or submit events
but do not mutate audit records directly.

## External dependencies

PostgreSQL and RabbitMQ or HTTP ingestion. Storage choices require volume-based review.

## Error handling and testing

Protect against unauthorized reads and duplicate ingestion. Test tenant isolation,
retention, and actor/resource metadata.

## Deployment

Separate ingestion and query capacity where operational data justifies it.
