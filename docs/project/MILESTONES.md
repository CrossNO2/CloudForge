# CloudForge × ClubHub — Milestone Tracker

This document reconciles the **Master Project Roadmap v2.0**, **Production Engineering & Reliability Script v1.0**, and **Master Agent Instruction v1.0** into a single unified delivery and learning tracker (`M0`–`M13`).

## Status Legend

| Status | Meaning |
|---|---|
| `NOT_STARTED` | Work has not begun. |
| `IN_PROGRESS` | Actively being designed or implemented. |
| `BLOCKED` | Waiting on an external dependency, decision, or environment setup. |
| `IN_REVIEW` | Implementation and verification complete; awaiting Project Owner review. |
| `VERIFIED` | All tests and verification gates passed. |
| `ACCEPTED` | Reviewed, understood, approved by Project Owner, and committed/pushed. |

---

## Roadmap Overview

| ID | Milestone | Dependencies | Status | Git Commit |
|---|---|---|---|---|
| `M0` | Repository & Engineering Foundation | None | `ACCEPTED` | `13d574e` |
| `M1` | System Design, Database Foundation & Go Foundation | `M0` | `IN_PROGRESS` | — |
| `M2` | Identity Service MVP | `M1` | `NOT_STARTED` | — |
| `M3` | Member Service MVP | `M2` | `NOT_STARTED` | — |
| `M4` | Organization Service MVP | `M3` | `NOT_STARTED` | — |
| `M5` | Event Service MVP | `M4` | `NOT_STARTED` | — |
| `M6` | Attendance Service MVP | `M5` | `NOT_STARTED` | — |
| `M7` | Service Integration & Asynchronous Messaging | `M6` | `NOT_STARTED` | — |
| `M8` | Local Development Environment (Docker Compose) | `M7` | `NOT_STARTED` | — |
| `M9` | AWS Cloud Foundation | `M8` | `NOT_STARTED` | — |
| `M10` | CI/CD Pipelines & Terraform IaC | `M9` | `NOT_STARTED` | — |
| `M11` | Observability, Performance & Load Testing (`k6` / `pprof`) | `M10` | `NOT_STARTED` | — |
| `M12` | Production Reliability, SRE Labs, Security Ops, FinOps & PRR | `M11` | `NOT_STARTED` | — |
| `M13` | Future Product Expansion & MLOps (Python) | `M12` | `NOT_STARTED` | — |

---

## Milestone Details

### M0 — Repository & Engineering Foundation
- **Objective**: Establish a clean Git repository connected to GitHub, store foundational engineering conventions and ADR templates, and initialize the milestone tracker without creating empty placeholder service directories.
- **Scope**:
  - Initialize Git repository on `main` branch and link `origin` (`https://github.com/CrossNO2/CloudForge.git`).
  - Create `.gitignore`, `.env.example`, and root `README.md`.
  - Create `docs/project/MILESTONES.md`, `docs/architecture/CONVENTIONS.md`, `docs/adr/0000-template.md`, and `docs/adr/0001-architecture-and-tech-stack.md`.
- **Dependencies**: None.
- **Acceptance Criteria**:
  - Repository structure contains only files required for M0 (no empty service directories).
  - `.gitignore` blocks `.env`, secret keys, Terraform state, and build artifacts.
  - Engineering conventions and initial architectural decisions are documented and understood.
  - Project Owner approves the initial commit and push to `main`.
- **Status**: `ACCEPTED`
- **Test / Verification Evidence**:
  - Verified clean `git status`, `main` branch, and `origin` remote configuration.
  - Verified `git check-ignore` ignores `.env` and `*.key` files.
  - Verified no real secrets exist in any tracked file.
- **Learning Objectives**:
  - Understand Architecture Decision Records (ADRs) and trade-off documentation.
  - Understand incremental monorepo organization vs. premature scaffolding.
  - Understand Conventional Commits and secret hygiene in Git.
- **Git Commit Hash**: Recorded on `main` upon initial milestone commit
- **Known Limitations**:
  - Go SDK (`go`), `sqlc`, `golang-migrate`, `terraform`, and `k6` are not yet installed on the local workstation; Go SDK will be required before starting Go implementation in `M1`/`M2`.

---

### M1 — System Design, Database Foundation & Go Foundation
- **Objective**: Complete Phase 0 system design artifacts (PRD, Domain Model, Service Boundaries, Database Ownership, ERD, API Contracts, Authorization Matrix, Sequence Diagrams) and validate Go/PostgreSQL fundamentals with a focused foundation exercise.
- **Sub-phases**:
  - `M1A` — System Design Artifacts (`ACCEPTED`)
  - `M1B` — Go & PostgreSQL Foundation (`NOT_STARTED` — requires Go SDK)
- **Dependencies**: `M0` (`ACCEPTED`), Go SDK installed locally for `M1B`.
- **Status**: `IN_PROGRESS`

### M2 — Identity Service MVP
- **Objective**: Implement accounts, password hashing, JWT access tokens, refresh token rotation/revocation, RBAC, and club/department authorization middleware.
- **Dependencies**: `M1`.
- **Status**: `NOT_STARTED`

### M3 — Member Service MVP
- **Objective**: Implement member profiles, lifecycle state transitions (no hard deletes), independent `University Cohort` and `Club Cohort`, search/filtering/pagination, and status history.
- **Dependencies**: `M2`.
- **Status**: `NOT_STARTED`

### M4 — Organization Service MVP
- **Objective**: Implement clubs, departments, position catalog, single-active-department constraint, club/department appointments, and historical assignment records.
- **Dependencies**: `M3`.
- **Status**: `NOT_STARTED`

### M5 — Event Service MVP
- **Objective**: Implement event lifecycle, registration/cancellation, concurrency-safe capacity enforcement, business uniqueness, and request idempotency.
- **Dependencies**: `M4`.
- **Status**: `NOT_STARTED`

### M6 — Attendance Service MVP
- **Objective**: Implement multi-session attendance, expiring/rotatable QR tokens (no PII), replay protection, manual attendance fallback, and `UNIQUE(session_id, member_id)` enforcement.
- **Dependencies**: `M5`.
- **Status**: `NOT_STARTED`

### M7 — Service Integration & Asynchronous Messaging
- **Objective**: Connect core services via REST with timeouts, retries (backoff + jitter), circuit breakers where justified, and AWS SQS + DLQ + Outbox/Inbox patterns for async flows.
- **Dependencies**: `M6`.
- **Status**: `NOT_STARTED`

### M8 — Local Development Environment (Docker Compose)
- **Objective**: Standardize multi-service local execution using per-service Dockerfiles, Docker Compose, PostgreSQL containers, health checks, seed data, and reproducible integration tests.
- **Dependencies**: `M7`.
- **Status**: `NOT_STARTED`

### M9 — AWS Cloud Foundation
- **Objective**: Deploy ClubHub onto AWS using least-privilege IAM, private/public VPC subnets, ALB, ECR, ECS, private RDS PostgreSQL, S3, Secrets Manager, CloudWatch Logs/Alarms, and AWS Budgets.
- **Dependencies**: `M8`.
- **Status**: `NOT_STARTED`

### M10 — CI/CD Pipelines & Terraform IaC
- **Objective**: Automate code quality gates (`gofmt`, `go vet`, unit/race/integration tests, Docker build) and ECS deployments with rollback safety via GitHub Actions, and codify AWS infrastructure in modular Terraform.
- **Dependencies**: `M9`.
- **Status**: `NOT_STARTED`

### M11 — Observability, Performance & Load Testing
- **Objective**: Implement OpenTelemetry tracing, Prometheus/Grafana dashboards, alerting, `pprof` profiling, PostgreSQL query tuning (`EXPLAIN ANALYZE`), and `k6` load/stress/spike/soak tests for core ClubHub scenarios.
- **Dependencies**: `M10`.
- **Status**: `NOT_STARTED`

### M12 — Production Reliability, SRE Labs, Security Ops, FinOps & PRR
- **Objective**: Execute controlled `production-labs/` experiments (fault injection, backup/PITR restore, DR, SLI/SLO & error budgets, incident runbooks & postmortems, security audits, FinOps optimization) and pass the Production Readiness Review.
- **Dependencies**: `M11`.
- **Status**: `NOT_STARTED`

### M13 — Future Product Expansion & MLOps
- **Objective**: Expand ClubHub with Recruitment, Notification, Analytics, and Audit services, and introduce Python-based ML/MLOps pipelines (FastAPI, Scikit-learn, MLflow) once the core platform is stable.
- **Dependencies**: `M12`.
- **Status**: `NOT_STARTED`
