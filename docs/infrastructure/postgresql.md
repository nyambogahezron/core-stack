# PostgreSQL Organization

The development environment uses one PostgreSQL instance. Each service will own a
dedicated database or schema and a least-privilege role. Logical ownership must remain
separate even when the physical instance is shared.
