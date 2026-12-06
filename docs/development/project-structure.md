# Project Structure Conventions

Each independently deployable module belongs under `services/` or `platform/` and has
its own `go.mod`, Dockerfile, configuration, documentation, tests, and migration area.

Reusable technical packages belong under `packages/`. They must not import service domain
packages or encode business rules.

Documentation belongs under `docs/`; environment-specific deployment values belong under
`deployments/`; infrastructure topology belongs under `infrastructure/`.
