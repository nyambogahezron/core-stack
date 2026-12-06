# File Storage Service Architecture

## Overview

Owns file metadata, upload/download authorization, lifecycle, and S3-compatible storage abstraction.

## Responsibilities

Upload, download, signed URLs, validation, permissions, lifecycle, metadata, and storage provider adapters.

## Internal architecture

Keep HTTP upload/download mapping in `transport`, domain and use-case logic in `domain`
and `application`, and S3/MinIO adapters in `infrastructure`.

## API design

Proposed `/v1/` resources cover file metadata, upload requests, download URLs, permissions,
and lifecycle actions. Final contracts require review.

## Data ownership

Own file metadata, access grants, lifecycle state, and storage keys. Object contents live
in S3-compatible storage, referenced by records owned by this service.

## External dependencies

PostgreSQL and MinIO/S3. Identity and tenant authorization must come from documented
platform interfaces.

## Error handling and testing

Reject invalid size, type, and identifiers; distinguish storage outage from missing objects.
Test signed URLs, authorization, lifecycle, and provider adapters.

## Deployment

The API process and storage dependency must remain independently scalable and recoverable.
