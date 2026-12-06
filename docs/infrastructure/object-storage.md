# Object Storage

S3-compatible object storage or MinIO is used for file and generated document artifacts.
Databases store metadata and ownership identifiers, not large blobs.

Signed URLs should be short-lived and authorization must be checked before generation.
