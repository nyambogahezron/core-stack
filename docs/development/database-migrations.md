# Database Migration Conventions

Each service owns migrations for its logical database or schema. Migrations must:

- Be deterministic and ordered.
- Explain data backfills and rollback constraints.
- Avoid destructive changes without an explicit deprecation plan.
- Be reviewed for tenant isolation and ownership.
- Be executed by one service only.

No migration implementation or SQL schema exists in the scaffold.
