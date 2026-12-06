# Scheduler Service Architecture

## Overview

Provides reusable scheduling and background job execution coordination.

## Responsibilities

Schedules, recurring and delayed jobs, status, retries, execution history, and dispatch.

## Internal architecture

Use API and worker entry points with domain scheduling rules, application use cases,
PostgreSQL persistence, and RabbitMQ dispatch adapters.

## API design

Proposed `/v1/` endpoints manage jobs and expose status/history. Contracts require review.

## Data ownership

Own schedule definitions, job state, retry metadata, and execution history.

## External dependencies

PostgreSQL and RabbitMQ.

## Error handling and testing

Jobs must be uniquely identified and dispatchable at-most-once or at-least-once according
to the documented execution policy. Test clock boundaries and duplicate dispatch.

## Deployment

Prevent multiple schedulers from creating duplicate work; document leader or locking strategy.
