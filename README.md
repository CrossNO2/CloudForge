# CloudForge × ClubHub

A cloud-native distributed university club management platform (**v3.0 — Real-World Club Management Edition**) and **Hybrid AI Agent Hub** built across three engineering pillars: **Software Engineering** (`ClubHub` in Go + Next.js BFF), **Cloud Infrastructure Engineering** (`Docker`, `AWS`, `Terraform`, `GitHub Actions`, Observability & SRE), and **AI Engineering** (`Python`, `FastAPI`, repo-local `Agent Skills`, controlled `MCP`, and multi-agent workflows).

Initial ClubHub stakeholder: **CLB Vẽ — HAU**.

## Project Pillars

1. **ClubHub (Software Engineering — The Product)** — An **admin-first internal club management platform** built for executive boards and department leaders (replacing fragmented Excel/Google Sheets). Ordinary members are managed entities and do not require login accounts or a Member Portal in MVP.
   - **Identity & Access Management**: Admin-only accounts (`SUPER_ADMIN`, `CLUB_ADMIN`, `BOARD_MEMBER`, `DEPARTMENT_LEADER`), JWT + rotating refresh tokens, login failure rate limiting, club/department authorization scopes, and security audit logging.
   - **Member Management & Spreadsheet Synchronization**: Member profiles, lifecycle states (`ACTIVE`, `SUSPENDED`, `ON_LEAVE`, `ALUMNI`, `INACTIVE`, `REJOINED`), independent `University Cohort` and `Club Cohort`, status history, plus structured **Excel/CSV** and **Google Sheets** synchronization (mapping, validation, preview, conflict resolution, and non-destructive deletion policy).
   - **Organization Management**: Clubs, departments, position catalog, single-active-department constraint, simultaneous club + department positions, and full appointment/transfer history.
   - **Event Management**: Event lifecycle (`DRAFT`, `PUBLISHED`, `CANCELLED`, `COMPLETED`), categories, status history, admin-managed `event_participants`, capacity protection, concurrency safety, and idempotency.
   - **Admin-Managed Attendance**: Multi-session attendance recorded directly by authorized managers (single, bulk, or import), statuses (`PRESENT`, `ABSENT`, `EXCUSED`), and full correction audit trail.
   - **Management Dashboard & Audit Log**: Real database-backed club/department/event/attendance metrics and immutable operational audit trails.

2. **CloudForge (Cloud Infrastructure & Operations Platform)** — Containerized local dev, AWS cloud foundation (`ECS`, `RDS`, `ALB`, `VPC`, `Secrets Manager`), CI/CD automation, Terraform IaC, OpenTelemetry/Prometheus/Grafana observability, `k6`/`pprof` performance testing, SRE fault labs, runbooks, FinOps, and future Python MLOps (`M15`).

3. **CloudForge Hybrid AI Agent Hub (AI Engineering Platform)** — A reusable AI agent orchestration platform (`AI-01`–`AI-08`, starting implementation after `FE2`/`FE3` closure) decoupled from ClubHub's Go domain logic, featuring Python `FastAPI` control plane/runtime (`services/agent-hub-api/`), repository-local Agent Skills (`skills/`), controlled read-only MCP integrations (`services/mcp-servers/`), Google Gemini API provider adapter + deterministic `MockProvider`, Human-in-the-Loop approvals, and an independent Next.js console (`apps/agent-hub/`).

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
| AI Engineering (Agent Hub) | Python 3.12, FastAPI, Pydantic v2, Official Python MCP SDK, Google Gemini API (+ MockProvider), independent Next.js (`apps/agent-hub`), isolated PostgreSQL (`agent_hub_db`) |
| Future MLOps (`M15`) | Python, FastAPI, Scikit-learn, MLflow |

## Repository Layout & Local Quick Start

```text
apps/
  web/                    # ClubHub Admin Console (Next.js 15 BFF on :3000)
  agent-hub/              # Decoupled AI Agent Hub Console (Next.js 15 BFF on :3001)
services/
  identity-service/       # Go RBAC & JWT/refresh auth (:8081)
  member-service/         # Go Members, Cohorts, CSV/XLSX/Google Sheets Sync (:8082)
  organization-service/   # Go Clubs, Departments, Positions (:8083)
  event-service/          # Go Events & Capacity Registration (:8084)
  attendance-service/     # Go Multi-Session Attendance (:8085)
  dashboard-service/      # Go Read-Only Aggregations & Audit Logs (:8086)
  agent-hub-api/          # Python FastAPI Agent Control Plane, OTel & Gemini/Mock (:8090)
  mcp-servers/            # Controlled Read-Only MCP servers (stdio)
skills/                   # Version-controlled Repo Agent Skills + Validator
infra/
  postgres/               # Multi-DB init, migrations & seed scripts
  terraform/              # AWS VPC, RDS/Redis, ClubHub ECS & Agent Hub ECS modules (M11, AI-08)
.github/workflows/        # Automated Go, Next.js, AI Hub & Terraform CI/CD (M12)
```

```powershell
# 1. Start ClubHub (PostgreSQL + Redis + 6 Go microservices + Next.js Web on :3000)
docker compose up -d

# 2. (Optional) Start Hybrid AI Agent Hub alongside ClubHub (:3001 + :8090)
docker compose -f docker-compose.yml -f docker-compose.ai-hub.yml up -d
```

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
- [ADR-0007: Hybrid AI Agent Hub Architecture & Platform Boundaries](docs/adr/0007-hybrid-ai-agent-hub-architecture.md)
- [ADR-0008: MCP Security Boundaries & Multi-Agent Orchestration Governance](docs/adr/0008-mcp-security-and-orchestration-governance.md)
- [AI Engineering Roadmap (`AI-01`–`AI-08`)](docs/ai/AI_ENGINEERING_ROADMAP.md)
- [Hybrid Agent Hub Technical Specification](docs/ai/AGENT_HUB_SPEC.md)
- [Agent Hub Security & Governance Specification](docs/ai/SECURITY_GOVERNANCE.md)

## Project Philosophy

> *Build a real product. Learn through real engineering decisions. Validate with real users. Use AI without surrendering engineering judgment.*
