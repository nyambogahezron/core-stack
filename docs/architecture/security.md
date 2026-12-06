# Architecture Security

Security is enforced at every boundary. The API gateway handles external authentication
and coarse routing, while services enforce application and tenant authorization.

## Principles

- Least privilege for services, database roles, and object storage
- Short-lived and revocable application credentials
- Signed or authenticated webhooks
- No credentials in source or logs
- TLS for external and production network traffic
- Tenant isolation at the application and data layers
- Stable error responses that omit internal details
- Auditable administrative actions

Threat models and security reviews are required for API key handling, webhook signing,
file authorization, and provider integrations.
