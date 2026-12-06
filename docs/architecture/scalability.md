# Scalability

Scalability will be introduced by separating workload types, not by prematurely introducing
every distributed technology.

## Initial approach

- Stateless API processes
- Separate API and worker entry points
- Redis caching for explicitly identified read-heavy data
- RabbitMQ queues for asynchronous workloads
- PostgreSQL indexes and connection pools sized from evidence
- Object storage for large artifacts

## Future approach

Horizontal scaling requires load balancer or gateway support, shared-state safety,
idempotent consumers, and observable queue depth. Kubernetes remains deferred until
operational need is demonstrated.
