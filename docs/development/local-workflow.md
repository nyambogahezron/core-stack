# Local Development Workflow

```bash
go work sync
docker compose up -d
go test ./...
docker compose down
```

Run service-specific tests from the service directory when the repository-wide test suite
is too broad. Each service should provide Make targets or documented commands once source
exists. Avoid starting infrastructure that is not needed for the test.
