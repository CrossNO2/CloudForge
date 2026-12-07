---
name: go-backend-engineering
version: 1.0.0
description: Build, review, and test CloudForge ClubHub Go microservices using Chi, pgxpool, sqlc, scoped RBAC, idempotency, and race-safe testing.
activation_conditions:
  - Go backend API endpoint
  - Chi handler or middleware
  - sqlc query or pgxpool service
  - Go service race test
allowed_tags: [go, chi, sqlc, pgx, clubhub-backend]
---

## Required Context
- Target service directory (`services/identity-service`, `member-service`, `organization-service`, `event-service`, `attendance-service`, or `dashboard-service`).
- [Service Boundaries](../../docs/architecture/SERVICE_BOUNDARIES.md) and [Authorization Matrix](../../docs/architecture/AUTHORIZATION_MATRIX.md).
- [CloudForge Go Standards](references/clubhub-go-standards.md) and [OpenAPI Contract](../../docs/api-contracts/openapi.yaml).

## Instructions
1. Derive `actor_account_id`, roles, `club_id`, and `department_id` strictly from verified JWT middleware context, never trusting client JSON fields for tenancy scope.
2. Propagate `r.Context()` down into every repository call, external HTTP call (with explicit deadlines), and transaction.
3. Wrap multi-table state changes, capacity checks, and refresh rotations inside explicit PostgreSQL transactions (`pgx.Tx`) and emit an immutable `audit_logs` entry inside the same logical unit of work.
4. Implement `Idempotency-Key` SHA-256 request body verification for duplicate-sensitive POST endpoints (sync confirmation, participant registration).
5. Return structured `ErrorEnvelope` (`code`, `message`, `request_id`, optional `details`) using the service's HTTP helper.

## Expected Outputs
- Idiomatic Go handler, service/domain logic, sqlc query SQL + generated Go, and unit + PostgreSQL integration tests runnable with `-race`.
- Corresponding updates to `docs/api-contracts/openapi.yaml` whenever request/response contracts change.

## Constraints
- Never query another microservice's PostgreSQL database directly (except `dashboard-service`, which is strictly read-only across all 5 service DBs).
- Never modify already-applied SQL migrations (`000001`, `000002`); always add additive sequential migrations.
- Never log JWTs, refresh tokens, passwords, or PII in `slog` structured logs.

## Verification Checklist
- [ ] `gofmt -l .` produces empty output.
- [ ] `go vet ./...` passes cleanly.
- [ ] `go test -count=1 -race ./...` passes (covering happy path, `403` cross-club/escalation, and concurrent races).
- [ ] `go build ./cmd/server` succeeds cleanly.

## References
- [CloudForge Go Standards](references/clubhub-go-standards.md)
- [Go Chi Handler Skeleton](templates/handler-skeleton.go.tmpl)
- [Core API Contracts](../../docs/api-contracts/CORE_API_CONTRACTS.md)

## Examples
- See [Evaluation Tasks](evals/tasks.json) for representative Go Chi handler, idempotent endpoint, and concurrency test tasks.
