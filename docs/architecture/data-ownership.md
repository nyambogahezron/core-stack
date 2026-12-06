# Data Ownership

Every service owns a logical database namespace and all mutations to it. Other services
read through APIs or consume published events instead of querying shared tables directly.

The initial environment may place several logical databases on one PostgreSQL cluster,
but a service may not access another service's tables or credentials.

## Ownership table

| Capability | Owning component |
|---|---|
| Email templates and delivery records | Email Service |
| Notification preferences and history | Notification Service |
| File metadata | File Storage Service |
| Webhooks and delivery logs | Webhook Service |
| SMS records | SMS Service |
| Audit events | Audit Log Service |
| Schedules and job history | Scheduler Service |
| Generated document metadata | PDF Service |
| Application usage events | Analytics Service |

Sharing a tenant identifier is metadata, not authorization. Tenant access must be enforced
by the service handling the operation.
