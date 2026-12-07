# CloudForge × ClubHub

A cloud-native distributed university club management platform (**v3.0 — Real-World Club Management Edition**) built incrementally in **Go** and **PostgreSQL**, deployed and operated on **AWS** with **Terraform**, **Docker**, **GitHub Actions**, and full-stack **Observability & Production Engineering** practices.

Initial stakeholder: **CLB Vẽ — HAU**.

## Project Pillars

1. **ClubHub (The Product)** — An **admin-first internal club management platform** built for executive boards and department leaders (replacing fragmented Excel/Google Sheets). Ordinary members are managed entities and do not require login accounts or a Member Portal in MVP.
   - **Identity & Access Management**: Admin-only accounts (`SUPER_ADMIN`, `CLUB_ADMIN`, `BOARD_MEMBER`, `DEPARTMENT_LEADER`), JWT + rotating refresh tokens, login failure rate limiting, club/department authorization scopes, and security audit logging.
   - **Member Management & Spreadsheet Synchronization**: Member profiles, lifecycle states (`ACTIVE`, `SUSPENDED`, `ON_LEAVE`, `ALUMNI`, `INACTIVE`, `REJOINED`), independent `University Cohort` and `Club Cohort`, status history, plus structured **Excel/CSV** and **Google Sheets** synchronization (mapping, validation, preview, conflict resolution, and non-destructive deletion policy).
   - **Organization Management**: Clubs, departments, position catalog, single-active-department constraint, simultaneous club + department positions, and full appointment/transfer history.
   - **Event Management**: Event lifecycle (`DRAFT`, `PUBLISHED`, `CANCELLED`, `COMPLETED`), categories, status history, admin-managed `event_participants`, capacity protection, concurrency safety, and idempotency.
   - **Admin-Managed Attendance**: Multi-session attendance recorded directly by authorized managers (single, bulk, or import), statuses (`PRESENT`, `ABSENT`, `EXCUSED`), and full correction audit trail.
   - **Management Dashboard & Audit Log**: Real database-backed club/department/event/attendance metrics and immutable operational audit trails.

2. **CloudForge (The Engineering Platform)** — Containerized local dev, AWS cloud foundation, CI/CD automation, Terraform IaC, OpenTelemetry/Prometheus/Grafana observability, `k6`/`pprof` performance testing, SRE fault labs, runbooks, FinOps, and future Python MLOps (`M15`).

## Architecture Principles

- **Account ≠ Member**: Login accounts are solely for authorized managers in MVP; club members exist independently in `member_db`.
- **Incremental Microservices**: Services (`identity`, `member`, `organization`, `event`, `attendance`, and future `audit` extraction if justified) are created phase by phase along domain boundaries. Spreadsheet Sync starts as a bounded module inside `member-service`.
- **Strict Database Ownership**: Each service owns its PostgreSQL database/schema and credentials; cross-service database queries are forbidden.
- **Multi-Club Isolation**: Every club-scoped entity carries `club_id`, enforced on the backend from verified auth context—never trusted from client payloads.
- **Role ≠ Position**: Organizational positions (`Position`) never implicitly grant system access (`Role`).

## Technology Stack

| Layer | Technology |
|---|---|
| Frontend & BFF | TypeScript, Next.js (App Router + Route Handlers BFF), React, Tailwind CSS, `shadcn/ui`, React Hook Form, Zod, TanStack Query, Playwright, Vitest |
| Backend | Go (`net/http`, `Chi`, `pgx`, `sqlc`, `golang-migrate`, `go-playground/validator`, `slog`) |
| Database & Session Store | PostgreSQL (Amazon RDS in cloud), Redis / Valkey (ephemeral Next.js BFF sessions) |
| Testing & Profiling | Go `testing`, `Testcontainers for Go`, `pprof`, `k6` |
| Containers & Orchestration | Docker, Docker Compose, Amazon ECR, Amazon ECS, AWS ALB |
| Cloud & IaC | AWS (VPC, IAM, S3, SQS, Secrets Manager, CloudWatch), Terraform |
| CI/CD | GitHub Actions |
| Observability | OpenTelemetry, Prometheus, Grafana, CloudWatch |
| Future MLOps | Python, FastAPI, Scikit-learn, MLflow |

## Project Documentation

- [Milestone Tracker (`M0`–`M15`)](docs/project/MILESTONES.md) — Unified delivery, Release 1/2, and learning roadmap.
- [Product Requirements Document (PRD v3.0)](docs/product/PRD.md) — Product scope, sync workflow, and stakeholder validation.
- [Domain Model](docs/architecture/DOMAIN_MODEL.md) — Bounded contexts, state machines, and domain invariants.
- [Service Boundaries](docs/architecture/SERVICE_BOUNDARIES.md) — Service ownership and sequence diagrams.
- [Database ERD](docs/database/ERD.md) — PostgreSQL schemas, constraints, and indexes.
- [Authorization Matrix](docs/architecture/AUTHORIZATION_MATRIX.md) — Admin RBAC + club/department data scopes.
- [Core API Contracts](docs/api-contracts/CORE_API_CONTRACTS.md) — REST API v1 specification.
- [Engineering Conventions](docs/architecture/CONVENTIONS.md) — Git workflow, error envelope, logging, and Go standards.
- [ADR-0001: Architecture & Tech Stack](docs/adr/0001-architecture-and-tech-stack.md)
- [ADR-0002: Pivot to v3.0 Admin-First Real-World Edition](docs/adr/0002-v3-admin-first-pivot.md)
- [ADR-0003: Next.js Admin Web Application Frontend (`apps/web`)](docs/adr/0003-nextjs-admin-frontend.md)
- [ADR-0004: Next.js BFF Session Strategy, Token Lifecycle & CSRF Protection](docs/adr/0004-nextjs-bff-session-and-csrf.md)
- [ADR-0005: AWS Frontend Hosting — ECS Fargate + ALB vs Amplify](docs/adr/0005-aws-frontend-hosting-ecs-vs-amplify.md)
- [ADR-0006: Frontend Milestone Extension (`FE2`, `FE3`) & Branch Synchronization](docs/adr/0006-frontend-milestone-extension-and-branches.md)

## Project Philosophy

> *Build a real product. Learn through real engineering decisions. Validate with real users. Use AI without surrendering engineering judgment.*
