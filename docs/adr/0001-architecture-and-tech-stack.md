# ADR-0001: Go-First Incremental Microservices & PostgreSQL Architecture

- **Status**: Accepted
- **Updated by**: [ADR-0002](./0002-v3-admin-first-pivot.md) (v3.0 admin-first product scope)
- **Date**: 2026-12-06
- **Authors**: Project Owner, Antigravity (Orchestrator)

## Context

CloudForge × ClubHub is both a real-world university club management product (**ClubHub**) and a cloud-native systems engineering platform (**CloudForge**). The system must support:
- Multi-club data isolation from day one (even if initially deployed for a single club).
- Strict separation between organizational `Position` and system authorization `Role`.
- Concurrency-safe operations (preventing event overselling and duplicate QR check-ins).
- Independent service evolution, automated CI/CD, AWS cloud deployment, observability, and production reliability labs.
- Progressive skill growth for the Project Owner without introducing premature operational complexity.

## Decision

1. **Go-First Backend Stack**:
   - Build backend services in **Go** using `net/http`, `Chi` router, `pgx` driver, `sqlc` for type-safe SQL code generation, `golang-migrate` for versioned schema migrations, `go-playground/validator` for input validation, and `slog` for structured logging.
   - Use standard Go `testing` plus `Testcontainers for Go` for real PostgreSQL integration tests, and `pprof` for profiling.
2. **Incremental Microservices by Bounded Context**:
   - Partition ClubHub into five core domain services: `identity-service`, `member-service`, `organization-service`, `event-service`, and `attendance-service`.
   - Build services **incrementally**, one milestone at a time, rather than scaffolding empty directories or services upfront.
3. **Database-per-Service Ownership on PostgreSQL**:
   - Each service exclusively owns its own PostgreSQL database/schema and credentials.
   - No service may query another service's database directly; cross-service interactions go through explicit APIs or asynchronous domain events.
4. **Synchronous REST First, Asynchronous Messaging When Justified**:
   - Initial inter-service communication uses REST/JSON over HTTP with explicit timeouts, retries, and context deadlines.
   - Introduce **Amazon SQS**, Dead Letter Queues (DLQ), and Outbox/Inbox patterns only when asynchronous decoupling or eventual consistency is required (`M7`).
5. **Domain Integrity & Authorization Enforcement**:
   - Enforce `club_id` scoping at the backend from verified authentication context—never trust `club_id` from client payloads.
   - Protect critical invariants (e.g., unique event registration, unique `(session_id, member_id)` attendance, single active department) using PostgreSQL constraints and transactions in addition to application validation.
6. **Defer Heavy Infrastructure & MLOps**:
   - Deploy on **Amazon ECS + ALB + RDS PostgreSQL** managed by **Terraform**, deferring Kubernetes, gRPC, and Python/MLOps (`FastAPI`, `Scikit-learn`, `MLflow`) until their corresponding milestones are justified.

## Alternatives Considered

1. **Full ORM (e.g., GORM) instead of `pgx` + `sqlc`**
   - *Pros*: Faster initial CRUD boilerplate.
   - *Cons*: Obscures SQL execution plans, transactions, locking behavior, and N+1 issues—contradicting the goal of mastering PostgreSQL internals (`EXPLAIN ANALYZE`, isolation levels, row locks).
   - *Outcome*: Rejected in favor of explicit SQL via `sqlc` + `pgx`.
2. **Single Shared Database Schema across Services**
   - *Pros*: Easy cross-domain SQL joins.
   - *Cons*: Creates tight coupling, prevents independent schema evolution, and breaks microservice data ownership.
   - *Outcome*: Rejected; a single PostgreSQL server may host multiple logical databases/schemas in early environments to save cost, but logical isolation and separate credentials remain strict.
3. **Kubernetes (EKS) & gRPC from Day 1**
   - *Pros*: Industry-standard orchestration and high-throughput binary RPC.
   - *Cons*: High cognitive overhead, cluster management cost, and unnecessary complexity before core domain services and observability exist.
   - *Outcome*: Deferred; ECS + ALB + REST/JSON provides simpler operational boundaries while preserving distributed systems rigor.

## Consequences

### Positive
- Strong alignment between code, SQL behavior, and PostgreSQL reliability/performance engineering.
- Clear bounded contexts and clean Git history as each service is introduced sequentially.
- Low AWS baseline complexity with a clear upgrade path via Terraform.

### Negative / Trade-offs
- Cross-service queries (e.g., combining member profile with event registration) require explicit API composition or replicated read state instead of SQL joins.
- Managing multiple Go modules in a monorepo requires consistent shared conventions (`docs/architecture/CONVENTIONS.md`) and disciplined API contracts.

### Risks & Mitigations
- **Risk**: Distributed failures (timeouts, partial failures, duplicate messages) once services communicate.
  - *Mitigation*: Enforce context deadlines, idempotency keys, DB uniqueness constraints, and Outbox/Inbox patterns (`M5`–`M7`, `M12`).
- **Risk**: Inconsistent conventions across services as they are built over multiple phases.
  - *Mitigation*: Lock core error, logging, and Git conventions in `M0` before any service code is written.
