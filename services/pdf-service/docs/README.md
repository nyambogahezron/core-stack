# PDF Generation Service Architecture

## Overview

Provides reusable document generation and metadata.

## Responsibilities

PDF generation, templates, invoices, reports, document metadata, and storage integration.

## Internal architecture

Separate template/domain rules, use cases, HTTP adapters, workers, and document storage adapters.

## API design

Proposed `/v1/` endpoints submit generation requests and retrieve metadata/status.
Contracts require review.

## Data ownership

Own generation requests, template references, document metadata, and status.

## External dependencies

PostgreSQL, RabbitMQ, PDF engine selected after review, and S3-compatible storage.

## Error handling and testing

Distinguish invalid templates/data from renderer or storage failures. Test deterministic
rendering and tenant-scoped download authorization.

## Deployment

Run CPU-intensive workers separately and set bounded execution and artifact size limits.
