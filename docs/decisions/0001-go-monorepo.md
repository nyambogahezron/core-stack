# 0001 — Use a Go Monorepo

- Status: accepted
- Date: 2026-12-07

## Context

The project needs independent service modules while keeping initial learning and local
operation simple.

## Decision

Use one repository with one Go module per independently deployable service or platform
component and a repository-level `go.work`.

## Alternatives considered

- Separate repositories for every service
- One shared Go module

## Consequences

Cross-module development is easier, but CI and ownership boundaries must be maintained
as the repository grows.
