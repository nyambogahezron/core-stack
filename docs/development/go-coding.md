# Go Coding Standards

## Structure

- Keep `cmd/` limited to process entry points.
- Keep `domain/` independent of framework and infrastructure types.
- Keep use-case orchestration in `application/`.
- Implement external interfaces in `infrastructure/`.
- Keep HTTP and worker adapters in `transport/` or `workers/`.
- Prevent infrastructure imports from leaking into domain code.

## Style

- Follow `gofmt` and standard Go naming conventions.
- Prefer small interfaces declared near their consumers.
- Validate boundaries; do not trust transport or external data.
- Wrap errors with operation context.
- Do not log secrets or raw provider credentials.
- Avoid shared mutable state and unchecked goroutines.
