# Development Environment Setup

## Prerequisites

- Go 1.22 or newer
- Docker and Docker Compose
- Make
- Git and GitHub CLI

## Initial setup

```bash
cp .env.example .env
go env GOWORK
go work sync
docker compose up -d
```

Replace placeholder values in local configuration. Do not commit `.env`.
Infrastructure passwords in `.env.example` are development placeholders only.

## Validation

At the scaffold stage, validate configuration with:

```bash
go work sync
docker compose config
docker compose ps
```
