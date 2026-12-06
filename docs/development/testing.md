# Testing Strategy

The repository will use:

- Unit tests for domain rules and application use cases
- Integration tests for PostgreSQL, Redis, RabbitMQ, and object storage adapters
- API tests for transport behavior and validation
- Contract tests for synchronous and asynchronous service boundaries
- End-to-end tests for critical learning scenarios

Tests must isolate data, avoid shared mutable fixtures, and clean up external resources.
Test databases and queues should use unique namespaces or disposable containers.
