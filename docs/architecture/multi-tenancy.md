# Multi-Tenancy

Applications and tenants are modeled as separate platform concepts. Applications are
registered clients of the platform. Tenants represent resource-owning customers or groups.

```mermaid
flowchart LR
    App[Application] --> TenantA[Tenant A]
    App --> TenantB[Tenant B]
    TenantA --> ResourcesA[Service Resources]
    TenantB --> ResourcesB[Service Resources]
```

Every authenticated operation should carry application and tenant scope through the
request context. Authorization must not rely only on an API key being valid.

Tenant isolation is enforced by:

- API gateway and application-key authorization
- Tenant identifiers on owned records
- Tenant-filtered queries
- Tenant-scoped object prefixes
- Tenant-scoped queues and event metadata where required
- Tests that attempt cross-tenant access
