---
name: database-engineering
version: 1.0.0
description: Design and review CloudForge PostgreSQL schemas, golang-migrate migrations, constraints, partial indexes, and EXPLAIN ANALYZE queries.
activation_conditions:
  - PostgreSQL schema or golang-migrate migration
  - database constraint, partial unique index, or FOR UPDATE lock
  - EXPLAIN ANALYZE slow query optimization
  - schema_migrations version tracking
allowed_tags: [postgresql, migrations, golang-migrate, sqlc, erd]
---

## Required Context
- [Database ERD](../../docs/database/ERD.md) and [Service Boundaries](../../docs/architecture/SERVICE_BOUNDARIES.md).
- Target service `migrations/` folder and `infra/postgres/migrate-all.sh`.
- [CloudForge Postgres Standards](references/clubhub-postgres-standards.md).

## Instructions
1. Preserve strict database ownership: each microservice owns only its isolated PostgreSQL database (`identity_db`, `member_db`, `organization_db`, `event_db`, `attendance_db`; plus future `agent_hub_db`).
2. Create **new, sequential, additive** `NNNNNN_description.up.sql` and `.down.sql` migration pairs; never edit already-applied migrations (`000001`, `000002`).
3. Enforce core business invariants directly in PostgreSQL constraints and partial unique indexes rather than relying solely on application checks.
4. Use row-level locking (`SELECT ... FOR UPDATE`) or conditional atomic updates (`WHERE registered_count < capacity`) to prevent concurrency races.
5. Verify query performance using `EXPLAIN (ANALYZE, BUFFERS)` and appropriate `(club_id, ...)` composite indexes.

## Expected Outputs
- Paired reversible `.up.sql` / `.down.sql` migrations, updated `sqlc` queries if needed, index rationale, and rollback verification steps.

## Constraints
- Never issue cross-database joins or writes between ClubHub services (only `dashboard-service` holds read-only pools to the 5 DBs).
- Keep `golang-migrate` `schema_migrations` single-row `(version BIGINT, dirty BOOLEAN)` tracking intact; never alter `schema_migrations` manually unless executing a verified rollback procedure.
- Never hard-delete club members with operational history; use status transitions and `missing_from_source` flags.

## Verification Checklist
- [ ] `migrate up` -> `migrate down 1` -> `migrate up` executes cleanly without orphaned objects.
- [ ] `infra/postgres/migrate-all.sh` idempotency check passes without `dirty = true`.
- [ ] Uniqueness, foreign-key, and concurrency race tests pass (`go test -count=1 -race ./...`).

## References
- [CloudForge Postgres Standards](references/clubhub-postgres-standards.md)
- [Migration Pair Template](templates/migration-pair.sql.tmpl)
- [Database ERD](../../docs/database/ERD.md)

## Examples
- See [Evaluation Tasks](evals/tasks.json) for additive migration, partial unique index concurrency, and `EXPLAIN ANALYZE` optimization tasks.
