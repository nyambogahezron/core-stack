# Docker Compose Development Environment

The root Compose file starts PostgreSQL, Redis, RabbitMQ, and MinIO. Prometheus and
Grafana use the `observability` profile.

```bash
docker compose up -d
docker compose --profile observability up -d
docker compose down
```

This environment is for local development, not a production deployment definition.
