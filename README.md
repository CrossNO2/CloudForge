# CloudForge × ClubHub

A cloud-native distributed university club management system built incrementally in **Go** and **PostgreSQL**, deployed and operated on **AWS** with **Terraform**, **Docker**, **GitHub Actions**, and full-stack **Observability & Production Engineering** practices.

## Project Pillars

1. **ClubHub (The Product)** — Multi-club university club management platform covering five core bounded contexts:
   - **Identity Service**: Accounts, authentication (JWT + Refresh Tokens), token revocation, RBAC, and club/department authorization scopes.
   - **Member Service**: Member profiles, lifecycle states (`Active`, `Suspended`, `On Leave`, `Alumni`, `Inactive`, `Rejoined`), independent `University Cohort` and `Club Cohort`, and status history.
   - **Organization Service**: Clubs, departments, position catalog, department transfers, and appointments with full historical tracking.
   - **Event Service**: Event lifecycle (`Draft`, `Published`, `Cancelled`, `Completed`), concurrency-safe registrations, capacity enforcement, and request idempotency.
   - **Attendance Service**: Multi-session QR attendance, expiring/rotatable QR tokens without PII, replay protection, and duplicate check-in prevention.

2. **CloudForge (The Engineering Platform)** — Cloud infrastructure, CI/CD automation, observability, performance engineering, chaos/fault labs, incident runbooks, FinOps, and future MLOps workloads.

## Architecture Principles

- **Incremental Microservices**: Services are introduced phase by phase along clear domain boundaries—never pre-created as empty directories.
- **Strict Database Ownership**: Each service owns its own database/schema and credentials. Cross-service database queries are forbidden.
- **Multi-Club Isolation**: Every club-scoped entity carries `club_id`, enforced and validated at the backend from verified auth context—never trusted from client payloads.
- **Role ≠ Position**: Organizational positions (`Position`) do not automatically grant system access permissions (`Role`).
- **Synchronous First, Async When Justified**: REST/JSON over HTTP initially; AWS SQS + Dead Letter Queues + Outbox/Inbox patterns introduced when asynchronous reliability is required.

## Technology Stack

| Layer | Technology |
|---|---|
| Backend | Go (`net/http`, `Chi`, `pgx`, `sqlc`, `golang-migrate`, `go-playground/validator`, `slog`) |
| Database | PostgreSQL (Amazon RDS in cloud) |
| Testing & Profiling | Go `testing`, `Testcontainers for Go`, `pprof`, `k6` |
| Containers & Orchestration | Docker, Docker Compose, Amazon ECR, Amazon ECS, AWS ALB |
| Cloud & IaC | AWS (VPC, IAM, S3, SQS, Secrets Manager, CloudWatch), Terraform |
| CI/CD | GitHub Actions |
| Observability | OpenTelemetry, Prometheus, Grafana, CloudWatch |
| Future MLOps | Python, FastAPI, Scikit-learn, MLflow |

## Project Documentation

- [Milestone Tracker](docs/project/MILESTONES.md) — Unified delivery & learning roadmap (`M0`–`M13`).
- [Engineering Conventions](docs/architecture/CONVENTIONS.md) — Git workflow, API/error response format, logging, and Go standards.
- [ADR-0001: Architecture & Tech Stack](docs/adr/0001-architecture-and-tech-stack.md) — Core architectural choices, alternatives, and trade-offs.
- [ADR Template](docs/adr/0000-template.md) — Standard format for recording future architecture decisions.

## Project Philosophy

> *Build it. Measure it. Break it safely. Understand it. Fix it. Verify it. Prevent it. Operate it reliably.*
