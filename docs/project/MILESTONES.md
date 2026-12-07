# CloudForge × ClubHub — Milestone Tracker (v3.0)

This document aligns the repository with **ClubHub × CloudForge v3.0 (Real-World Club Management Edition)** and defines unique milestones **`M0`–`M15`**.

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

## Roadmap Overview (`M0`–`M15`)

| ID | Milestone | Phase | Release Target | Dependencies | Status | Git Commit |
|---|---|---|---|---|---|---|
| `M0` | Product Discovery & Repository Foundation | Phase 0 | Foundation | None | `ACCEPTED` | `13d574e` |
| `M1` | Architecture & Database Foundation (v3.0 Alignment) | Phase 1 | Foundation | `M0` | `ACCEPTED` | v3.0 aligned on `docs` / `main` |
| `M2` | Identity & Authorization MVP | Phase 2 | Release 1 | `M1` | `ACCEPTED` | `9804a87` on `backend` / `main` |
| `M3` | Member Management MVP | Phase 3 | Release 1 | `M2` | `ACCEPTED` | merged to `backend` / `main` |
| `M4` | Spreadsheet File Synchronization (Excel / CSV) | Phase 4A–B | Release 1 | `M3` | `ACCEPTED` | `f4a0c3d` on `backend` |
| `M5` | Google Sheets Integration | Phase 4C | Release 2 | `M4` | `ACCEPTED` | `23ef06a` (`backend`), `1dbc2be` (`frontend`) |
| `M6` | Organization Management MVP | Phase 5 | Release 1 | `M3` | `ACCEPTED` | `56cfdd4` on `backend` |
| `M7` | Event Management MVP | Phase 6 | Release 2 | `M3`, `M6` | `ACCEPTED` | `7717134` on `backend` |
| `M8` | Admin-Managed Attendance MVP | Phase 7 | Release 2 | `M7` | `ACCEPTED` | `ac3fd78` on `backend` |
| `M9` | Management Dashboard & Audit Log | Phase 8 | Release 2 | `M2`–`M8` | `ACCEPTED` | `d69bc5c` on `backend` |
| `FE1` | Next.js Admin Web Application MVP (`apps/web`) | Phase 8B | Release 2 | `M2`–`M9` | `ACCEPTED` | `f6b5719` on `backend` |
| `FE2` | Next.js BFF Security, HttpOnly Cookie Sessions & Server Components | Phase 9B | Platform Security | `FE1`, `M10` | `ACCEPTED` | `994dbad`, `2f285f8` on `backend` |
| `FE3` | OpenAPI Typegen, Vitest Unit/Component Suite & Security E2E Gates | Phase 9C | Platform Quality | `FE2` | `ACCEPTED` | `51d16e4` on `backend` |
| `M10` | Containerized Development Environment (Docker Compose) | Phase 9 | Platform | `M2`–`M9` | `ACCEPTED` | `f8b85c0` on `backend` |
| `M11` | First AWS Deployment (VPC, ECS, ALB, RDS, Secrets) | Phase 10 | Cloud | `M10`, `FE2`, `FE3` | `ACCEPTED` | `72ab020` (`infrastructure`, IaC baseline) |
| `M12` | Automated CI/CD & Infrastructure as Code (Terraform) | Phase 11 | Cloud | `M11` | `ACCEPTED` | `72ab020` (`infrastructure`) |
| `M13` | Observability Foundation (OTel, Prometheus, Grafana) | Phase 12 | Operations | `M12` | `NOT_STARTED` | — |
| `M14` | Production Engineering, SRE Labs, Security Ops, FinOps & PRR | Phase 13 | Operations | `M13` | `NOT_STARTED` | — |
| `M15` | AI Infrastructure & MLOps Foundation (Python) | Phase 14 | Future | `M14` | `NOT_STARTED` | — |

### Real-World Stakeholder Releases (**CLB Vẽ — HAU**)
- **Release 1 (Initial Usable Admin Backend MVP)**: `M2` (Admin Auth & RBAC) + `M3` (Member CRUD/Search/History) + `M4` (Excel/CSV Sync) + `M6` (Departments & Assignments) — `ACCEPTED`.
- **Release 2 (Full Operations & Admin Web UI)**: `M7` (Events) + `M8` (Admin-Managed Attendance) + `M9` (Dashboard & Audit Log) + `FE1` (Next.js Admin Web Application per [ADR-0003](../adr/0003-nextjs-admin-frontend.md)), plus `M5` (Google Sheets Sync).

---

## Active & Upcoming Milestone Details

### M0 — Product Discovery & Repository Foundation
- **Objective**: Establish the clean Git repository, engineering conventions, ADR template, and milestone tracker.
- **Status**: `ACCEPTED` (`13d574e` on `main`).

### M1 — Architecture & Database Foundation
- **Objective**: Complete system design artifacts (PRD, Domain Model, Service Boundaries, ERD, Authorization Matrix, API Contracts, ADRs) and verify Go + PostgreSQL toolchain readiness (`go`, `sqlc`, `golang-migrate`, Docker).
- **Progress**:
  - v2.0 design baseline committed at `6378093` on `main` / `docs`.
  - v3.0 Architecture Alignment (`ADR-0002` and aligned design docs): `ACCEPTED`.
  - Go SDK 1.27.4, `sqlc` v1.31.1, `golang-migrate` v4.20.1, and Docker PostgreSQL verified locally.
- **Status**: `ACCEPTED`

### M2 — Identity & Authorization MVP
- **Objective**: Admin-only authentication (`SUPER_ADMIN`, `CLUB_ADMIN`, `BOARD_MEMBER`, `DEPARTMENT_LEADER`), bcrypt password hashing, JWT access tokens, rotating refresh tokens with reuse detection, admin-managed account creation (+ bootstrap), scoped RBAC middleware, login failure rate limiting, and security audit logging.
- **Progress**:
  - Slice 1 (`b6a71d5`), Slice 2 WIP (`f0e2968`), Slice 3A (`cd9d5f0` — migration `000002` + `sqlc`), and Slice 3B (v3.0 admin provisioning, RBAC scopes, lockout, sessions, audit logs) complete and verified with `go test -count=1 -race ./...` against PostgreSQL.
- **Acceptance Criteria (v3.0)**:
  1. Migration `000002` adds `accounts.failed_login_attempts`, `accounts.locked_until`, `roles.is_login_allowed` (`FALSE` for `MEMBER`/`APPLICANT`), `account_sessions`, and `audit_logs` cleanly (`up`/`down 1`/`up`) without modifying `000001`.
  2. Public self-registration does not exist (`404`); `SUPER_ADMIN` bootstrap is idempotent via env config; `POST /api/v1/accounts` (`SUPER_ADMIN`) and `POST /api/v1/clubs/{club_id}/admin-accounts` (`CLUB_ADMIN`) enforce role/club boundaries (`201`, `409` duplicate email).
  3. Login returns JWT + refresh token and tracks `account_sessions` (same `401` on bad email/password); refresh rotation uses `FOR UPDATE` and revokes `token_family_id` + `account_sessions` on token reuse; logout revokes token (`204`); `GET /api/v1/auth/me` returns scoped bindings.
  4. Repeated failed logins trigger temporary lockout (`429 TOO_MANY_REQUESTS`); successful login resets failure counter.
  5. Negative authorization tests pass for cross-club access (`403`), privilege escalation (`403`), `DEPARTMENT_LEADER` calling admin-provisioning endpoints (`403`), and assigning non-login roles (`422`/`403`).
  6. Security events (`LOGIN_SUCCESS`, `LOGIN_FAILED`, `ACCOUNT_LOCKED`, `TOKEN_REUSE_DETECTED`, `ADMIN_ACCOUNT_CREATED`, `ROLE_GRANTED`, `ROLE_REVOKED`) persist in `identity_db.audit_logs` with zero secrets/tokens.
  7. `sqlc generate`, `gofmt -l .`, `go vet ./...`, `go test -count=1 -race ./...`, and `go build ./cmd/server` all pass.
- **Status**: `ACCEPTED`

### M3 — Member Management MVP
- **Objective**: Member CRUD, search/filtering/pagination, lifecycle states (`ACTIVE`, `SUSPENDED`, `ON_LEAVE`, `ALUMNI`, `INACTIVE`, `REJOINED`), independent `University Cohort` / `Club Cohort`, status history, and `member_external_identifiers` (no hard deletes).
- **Progress**:
  - Slice 1 (`488a8f5` — `member_db`, migration `000001_init_member`, `sqlc`, health probes, DB integration tests) and Slice 2 (stateless JWT verification, scoped RBAC, Cohorts CRUD, Member CRUD, search/filter/pagination, lifecycle state machine, `audit_logs`, and E2E integration tests) verified with `go test -count=1 -race ./...`.
- **Dependencies**: `M2`. | **Status**: `ACCEPTED`

### M4 — Spreadsheet File Synchronization (Excel / CSV)
- **Objective**: Stage A (Excel `.xlsx`/CSV parsing, column mapping, validation, duplicate detection, preview, confirmed batch import) and Stage B (external record mapping, new/updated/unchanged/conflict detection, conflict resolution, non-destructive deletion marking, sync history) inside `member-service`.
- **Progress**:
  - Slice 1 (`fa9349f` — migration `000002_spreadsheet_sync`, `sqlc`, DB tests) and Slice 2 (`31c4e66` — `.csv`/`.xlsx` parser with `excelize`, `PENDING` preview → `Idempotency-Key` confirm/cancel, conflict resolution, `missing_from_source`, audit logs, E2E `-race` tests) merged into `backend` (`f4a0c3d`).
- **Dependencies**: `M3`. | **Status**: `ACCEPTED`

### M5 — Google Sheets Integration
- **Objective**: Stage C integration with Google Sheets API (approved OAuth / Service Account method per stakeholder setup), manual & scheduled sync, rate-limit handling, and sync status tracking.
- **Progress**:
  - Backend (`backend`, `23ef06a`): Implemented `HTTPGoogleSheetsFetcher` + `POST /api/v1/clubs/{club_id}/sync/google-sheets/preview` in `services/member-service/` with strict spreadsheet ID / range SSRF guards, response size caps, bounded `429`/5xx retries, and `-race` PostgreSQL integration tests (`db`, `httpapi`, `sync` pass).
  - Frontend (`frontend`, `1dbc2be`): Added `/api/v1/clubs/:clubId/sync/google-sheets/preview` to Next.js BFF allowlist (`allowlist.ts`) and implemented `GOOGLE_SHEETS` source creation + live Sheet ID / Range preview flow in `apps/web/src/features/imports/components/sync-view.tsx` (`tsc`, Vitest `15 passed`, `next build` exit `0`).
- **Dependencies**: `M4`. | **Status**: `ACCEPTED`

### M6 — Organization Management MVP
- **Objective**: Clubs, departments, position catalog (`CLUB` and `DEPARTMENT` scopes), single-active-department constraint, concurrent appointments, transfer/appointment history, and department-scoped authorization.
- **Progress**:
  - Slice 1 (`c67d6c5` — `organization_db`, migration `000001_init_organization`, `sqlc`, health probes, DB constraint tests) and Slice 2 (`8eeedc4` — HS256 JWT + scoped RBAC, clubs/departments/positions API, atomic department transfers, `member-service` read-projection hook, concurrent position appointments/revocations, `audit_logs`, E2E `-race` tests) merged into `backend` (`56cfdd4`).
- **Dependencies**: `M3`. | **Status**: `ACCEPTED`

### M7 — Event Management MVP
- **Objective**: Event lifecycle (`DRAFT`, `PUBLISHED`, `CANCELLED`, `COMPLETED`), `event_categories`, `event_status_history`, admin-managed `event_participants`, concurrency-safe capacity checks, duplicate prevention, and idempotency.
- **Progress**:
  - Slice 1 (`2e77317` — `event_db`, migration `000001_init_event`, `sqlc`, health probes, DB constraint & atomic capacity tests) and Slice 2 (`82c5e5b` — HS256 JWT + scoped RBAC, `member-service` active check, event lifecycle state machine, `Idempotency-Key` SHA-256 checks, concurrent last-seat race test, `audit_logs`, E2E `-race` tests) merged into `backend` (`7717134`).
- **Dependencies**: `M3`, `M6`. | **Status**: `ACCEPTED`

### M8 — Admin-Managed Attendance MVP
- **Objective**: Multi-session event attendance recorded by authorized managers (single, bulk, or import), statuses (`PRESENT`, `ABSENT`, `EXCUSED`), unique `(session_id, member_id)` enforcement, and `attendance_change_history` + audit trail. (No QR self-check-in in MVP.)
- **Progress**:
  - Slice 1 (`8be8552` — `attendance_db`, migration `000001_init_attendance`, `sqlc`, health probes, DB constraint tests) and Slice 2 (`4de8b86` — HS256 JWT + scoped RBAC, `event-service` participant import, single & duplicate-safe bulk recording, audited corrections restricted to club-wide admins, `audit_logs`, E2E `-race` tests) merged into `backend` (`ac3fd78`).
- **Dependencies**: `M7`. | **Status**: `ACCEPTED`

### M9 — Management Dashboard & Audit Log
- **Objective**: Real PostgreSQL-backed club/department/cohort/event/attendance statistics endpoints and queryable operational `audit_logs` across critical administrative actions.
- **Progress**:
  - `services/dashboard-service` (`77ea00f`) implemented pure read-only PostgreSQL aggregations (`GET /dashboard/overview`, scoped for `DEPARTMENT_LEADER`) and multi-DB federated `audit_logs` queries (`GET /audit-logs`, restricted to `SUPER_ADMIN` / `CLUB_ADMIN`) across all 5 service databases (`identity_db`, `member_db`, `organization_db`, `event_db`, `attendance_db`), verified with multi-DB E2E `-race` tests and merged into `backend` (`d69bc5c`).
- **Dependencies**: `M2`–`M8`. | **Status**: `ACCEPTED`

### FE1 — Next.js Admin Web Application MVP (`apps/web`)
- **Objective**: Build the admin-only Next.js App Router web application (TypeScript, Tailwind CSS, `shadcn/ui`, React Hook Form + Zod, OpenAPI-typed client, TanStack Query, Playwright E2E) covering all 9 admin UI modules defined in [ADR-0003](../adr/0003-nextjs-admin-frontend.md): Authentication, Dashboard, Member Management, Spreadsheet Import & Sync, Organization Management, Event Management, Attendance Management, Audit & Reports, and Account & Permission Management.
- **Progress**:
  - `docs/api-contracts/openapi.yaml` and `apps/web` implemented with Next.js 15 App Router, TypeScript strict mode, Tailwind CSS v4, shadcn/ui primitives, React Hook Form + Zod, TanStack Query, BFF API rewrites to all 6 Go backends, and Playwright E2E tests (`2 passed`), merged into `backend` (`f6b5719`).
- **Dependencies**: `M2`–`M9`. | **Status**: `ACCEPTED`

### FE2 — Next.js BFF Security, HttpOnly Cookie Sessions & Server Components
- **Objective**: Replace browser `localStorage` tokens and static build-time `next.config.ts rewrites()` with stateful Next.js BFF Route Handlers (`/api/auth/*`, allowlisted runtime `/api/v1/[...resource]`), `HttpOnly` `sid` cookies backed by Redis/Valkey (`ADR-0004`), single-flight refresh locking, CSRF protection, Server Components for dashboard layout/initial reads, feature-based module organization (`src/features/*`), `POST /api/v1/auth/logout-all` on `identity-service`, and Vietnamese (`VI`) default UI (keeping `VI/EN` and `Dark/Light` switchers).
- **Progress**:
  - Slice 1 (`994dbad`): Implemented Redis `SessionStore`, single-flight refresh locking, `HttpOnly` `sid` + CSRF cookies, `/api/auth/{login,logout,logout-all,refresh,session}` + `/api/v1/[...resource]` allowlisted proxy, runtime env config, and `identity-service` `logout-all`.
  - Slice 2: Added server session/fetch helpers (`server-session.ts`), hydrated `AuthProvider` via SSR `RootLayout`, organized `(auth)`/`(dashboard)` route groups + Server Component initial data loading + `src/features/*` modules, added `/members/[memberId]` detail/edit/history view, and switched default UI locale to Vietnamese (`VI`). Verified via `npm run build`, `npm run typecheck`, `npx playwright test` (3/3), Docker `web` rebuild (`healthy`), and live SSR checks.
- **Dependencies**: `FE1`, `M10`. | **Status**: `ACCEPTED`

### FE3 — OpenAPI Typegen, Vitest Suite & Security E2E Gates
- **Objective**: Complete full OpenAPI 3.1 request/response schemas in [openapi.yaml](../api-contracts/openapi.yaml), generate TypeScript contracts via `openapi-typescript`, establish Vitest unit/component tests (CSRF, cookies, single-flight refresh lock, forms/tables), and expand Playwright E2E to all 10 core workflows plus security checks (zero `localStorage` tokens, `HttpOnly` cookie flags, CSRF rejection, RBAC isolation).
- **Progress**:
  - Completed OpenAPI 3.1 component schemas and endpoint references in [openapi.yaml](../api-contracts/openapi.yaml) (including `POST /api/v1/auth/logout-all`), generated `src/lib/api/schema.d.ts` via `openapi-typescript` (`npm run api:typegen`), and derived `src/lib/api/types.ts` directly from generated OpenAPI schemas.
  - Added Vitest (`vitest.config.ts`, `tests/setup.ts`) covering BFF allowlist, CSRF/cookie security, concurrent single-flight refresh locking, API client headers/errors, and `<LoginView />` (`5 test files / 15 tests passed`).
  - Expanded Playwright (`e2e/admin-workflows.spec.ts` + live unmocked `e2e/security-gates.spec.ts`) across all 10 core admin workflows and real BFF redirect/CSRF/proxy gates (`9 passed`), verified with `npm run typecheck`, `npm run build`, and Docker `web` rebuild (`healthy`).
- **Dependencies**: `FE2`. | **Status**: `ACCEPTED`

### M10 — Containerized Development Environment
- **Objective**: Multi-service Dockerfiles, Docker Compose stack, local service networking, environment templates, health checks, synthetic seed data, and local integration tests.
- **Dependencies**: `M2`–`M9`. | **Status**: `ACCEPTED` (`f8b85c0` on `backend`; multi-stage Go/Next.js Dockerfiles, Postgres init + idempotent `migrate-all.sh` + `seed.sql`, and full 9-container live BFF smoke verification).

### M11 — First AWS Deployment
- **Objective**: Provision minimum necessary AWS foundation (IAM least privilege, VPC public/private subnets, ALB, ECR, ECS including `apps/web` per [ADR-0005](../adr/0005-aws-frontend-hosting-ecs-vs-amplify.md), private RDS PostgreSQL, Redis/Valkey session store, Secrets Manager, CloudWatch, AWS Budgets) with Project Owner approval before any billable resource creation.
- **Progress**:
  - Created modular Terraform 1.9+ IaC under `infra/terraform/` (`modules/vpc`, `modules/ecs-clubhub`, `modules/data`, and `environments/dev`) covering 3-tier VPC (`enable_nat_gateway=false` dev cost guard), ALB + 7 ECR repos + Fargate cluster + Secrets Manager + CloudWatch + AWS Budget cap, and private encrypted RDS PostgreSQL 16 + ElastiCache Redis 7 (`$0` live AWS spend; `terraform apply` gated on Project Owner AWS account & budget sign-off).
  - Verified with `hashicorp/terraform:1.9` (`fmt -check -recursive` and `init -backend=false && validate` → `Success! The configuration is valid.`).
- **Dependencies**: `M10`, `FE2`, `FE3`. | **Status**: `ACCEPTED` (`72ab020` on `infrastructure` — verified IaC baseline; `terraform apply` awaits Project Owner AWS account & budget approval)

### M12 — Automated CI/CD & Infrastructure as Code
- **Objective**: GitHub Actions (`gofmt`, `go vet`, `-race` tests, Docker image builds, deployment rollback safety) and modular Terraform with remote state and environment separation.
- **Progress**:
  - Implemented 4 GitHub Actions pipelines under `.github/workflows/` (`ci-go.yml` across all 6 Go services with Postgres 16 `-race` tests, `ci-web.yml` for `apps/web`, `ci-ai-hub.yml` for skills/MCP/Agent Hub, and `terraform-validate.yml` for HCL `fmt -check` + `validate`).
  - Added remote S3 + DynamoDB state locking template (`infra/terraform/environments/dev/backend.tf.example`) and verified all 4 YAML workflow manifests cleanly (`yaml.safe_load`).
- **Dependencies**: `M11`. | **Status**: `ACCEPTED` (`72ab020` on `infrastructure`)

### M13 — Observability Foundation
- **Objective**: Platform-wide standardized structured logging, Prometheus metrics, OpenTelemetry distributed tracing, Grafana/CloudWatch dashboards, and actionable alerts.
- **Dependencies**: `M12`. | **Status**: `NOT_STARTED`

### M14 — Production Engineering & Reliability Baseline
- **Objective**: Controlled `production-labs/` experiments (`pprof` CPU/memory/goroutine profiling, PostgreSQL `EXPLAIN ANALYZE` & pool/lock tuning, retry/timeout/circuit breaker/backpressure tests, `k6` load testing, backup/PITR restore, incident runbooks & blameless postmortems, security ops, FinOps, and PRR).
- **Dependencies**: `M13`. | **Status**: `NOT_STARTED`

### M15 — AI Infrastructure & MLOps Foundation
- **Objective**: Introduce Python ML/MLOps pipelines (`FastAPI`, `Scikit-learn`, `MLflow`, S3, model monitoring) only after core product and cloud foundation are mature and backed by validated club needs.
- **Dependencies**: `M14`. | **Status**: `NOT_STARTED`

---

## AI Engineering Track (`AI-01`–`AI-08` — Hybrid Agent Hub)

This parallel track introduces CloudForge's **Hybrid AI Agent Hub** ([ADR-0007](../adr/0007-hybrid-ai-agent-hub-architecture.md), [ADR-0008](../adr/0008-mcp-security-and-orchestration-governance.md), [AI_ENGINEERING_ROADMAP.md](../ai/AI_ENGINEERING_ROADMAP.md)) without altering historical `M0`–`M15` or `FE1`–`FE3` records. Code implementation for `AI-01`–`AI-08` starts **only after `FE2` and `FE3` complete**, and stays strictly distinct from `M15` (MLOps / model serving).

| ID | Workstream | Phase | Target | Dependencies | Status |
|---|---|---|---|---|---|
| `AI-01` | LLM-Assisted Software Engineering | AI Phase 1 | Engineering Guidelines & Templates | Slice A0, `FE2`, `FE3` | `ACCEPTED` |
| `AI-02` | Agent Skills Engineering | AI Phase 1 | Repo-Local `skills/` Library & Evals | `AI-01` | `ACCEPTED` |
| `AI-03` | MCP Engineering | AI Phase 2 | Controlled Read-Only MCP Servers | `AI-01` | `ACCEPTED` |
| `AI-04` | Multi-Agent Orchestration | AI Phase 3 | First 3–4 Role ClubHub Workflow | `AI-02`, `AI-03` | `ACCEPTED` |
| `AI-05` | Workflow Engineering | AI Phase 3 | FastAPI Runtime, State Machine & HITL | `AI-03`, `AI-04` | `ACCEPTED` |
| `AI-06` | CloudForge Agent Hub UI MVP | AI Phase 4 | Independent `apps/agent-hub/` Console | `AI-05` | `ACCEPTED` |
| `AI-07` | Governance & Agent Observability | AI Phase 5 | Evals, OTel Traces & Cost Metrics | `AI-05`, `AI-06` | `ACCEPTED` |
| `AI-08` | Independent Cloud Deployment | AI Phase 6 | Isolated AWS ECS / RDS / S3 Deploy | `AI-07`, `M11`, `M12` | `ACCEPTED` |

### AI-01 — LLM-Assisted Software Engineering
- **Objective**: Establish repeatable LLM usage guidelines, prompt/context templates, verification checklists, and evaluation examples.
- **Progress**:
  - Added [LLM_ENGINEERING_GUIDELINES.md](../ai/LLM_ENGINEERING_GUIDELINES.md), 3 structured prompt/context templates (`docs/ai/templates/{feature-implementation,pr-security-review,debugging-rca}.prompt.md`), and [baseline-examples.md](../ai/evals/baseline-examples.md).
- **Dependencies**: Slice A0, `FE2`, `FE3`. | **Status**: `ACCEPTED` (`3dbc239`)

### AI-02 — Agent Skills Engineering
- **Objective**: Build version-controlled repository skills in `skills/` (`go-backend-engineering`, `nextjs-frontend-engineering`, `database-engineering`, `security-review`) with schema checks and evaluation tasks.
- **Progress**:
  - Created `skills/_schema/skill.schema.json`, pure Python 3.12 stdlib `skills/_scripts/validate_skills.py` + `test_validate_skills.py`, `skills/README.md`, and 4 repo-local skills (`go-backend-engineering`, `nextjs-frontend-engineering`, `database-engineering`, `security-review`) with references, templates, and 12 evaluation tasks.
  - Verified via `python skills/_scripts/validate_skills.py` (`4` skills validated, `12/12` eval routing matches, `0` errors, `0` broken links) and `python -m unittest discover -s skills/_scripts -v` (`3` passed).
- **Dependencies**: `AI-01`. | **Status**: `ACCEPTED` (`3dbc239`)

### AI-03 — MCP Engineering
- **Objective**: Implement controlled read-only MCP servers (`mcp-repo-reader`, `mcp-postgres-inspector`) using the official Python `mcp` SDK with allowlists, read-only DB role enforcement, timeouts, and negative security tests.
- **Progress**:
  - Built `services/mcp-servers/` (`mcp 2.3.0` `MCPServer` over `stdio`) with shared `common/` secret redaction, `<untrusted_tool_output>` framing, and `stderr` JSON audit logger.
  - Implemented `repo_reader` (`list_files`, `read_file_range`, `search_code`, `git_status_diff`, `repo://readme` with `REPO_ROOT` confinement and `.env*`/key blocking) and `postgres_inspector` (`list_tables`, `describe_table`, `get_migration_versions`, `explain_select_query` with SQL keyword/comment/DB allowlist + Postgres `default_transaction_read_only=on` & `statement_timeout=3000`).
  - Verified with `pytest -v` (`27 passed in 3.34s`, including negative security tests, live PostgreSQL `ReadOnlySqlTransaction` enforcement on `localhost:5433`, and real `stdio_client` MCP protocol tests).
- **Dependencies**: `AI-01`. | **Status**: `ACCEPTED` (pushed `0653f9e` on `ai-hub`)

### AI-04 — Multi-Agent Orchestration
- **Objective**: Coordinate 3–4 core roles (`Architect`, `Backend/Frontend`, `QA & Security Reviewer`) with non-overlapping file ownership on a real ClubHub task, benchmarked against a Single-Agent baseline.
- **Progress**:
  - Defined 4 role-scoped specialized agents (`architect-agent`, `backend-agent`, `frontend-agent`, `qa-security-reviewer`) plus a comparison `single-agent-generalist` in `services/agent-hub-api/app/registries.py` with explicit skill routing and default-deny tool allowlists.
  - Enforced disjoint specialist path decomposition via `validate_non_overlapping_ownership` (`FILE_OWNERSHIP_CONFLICT` failure guard) and sequential specialist + security review handoffs.
  - Ran `tests/benchmark_single_vs_multi.py` across 3 representative ClubHub tasks under `MockModelProvider` against live `agent_hub_db` and recorded structural baseline results in `docs/ai/evals/single-vs-multi-agent-baseline.md`.
- **Dependencies**: `AI-02`, `AI-03`. | **Status**: `ACCEPTED` (pushed `96c2837` on `ai-hub`)

### AI-05 — Workflow Engineering
- **Objective**: Implement `services/agent-hub-api/` (Python FastAPI + Pydantic v2 + `agent_hub_db`), Google Gemini API + `MockProvider`, explicit checkpointed workflow state machine, retry/timeout/budget guardrails, and HITL approvals.
- **Progress**:
  - Built isolated `services/agent-hub-api/` (Python 3.12 + FastAPI + Pydantic v2 + `psycopg`) backed by dedicated PostgreSQL database `agent_hub_db` (`migrations/000001_init_agent_hub.up.sql`, 7 tables cleanly isolated from ClubHub's 5 DBs).
  - Implemented `GeminiModelProvider` (`x-goog-api-key`, structured JSON output, secret redaction, bounded `429`/5xx retries) alongside deterministic `MockModelProvider`.
  - Implemented explicit checkpointed state machine (`WorkflowOrchestrator`), `idempotency_key` resume (`resume_workflow`), dual HITL approval gates (`PLAN_APPROVAL`, `FINAL_ACCEPTANCE`) with `REVISION_REQUESTED` loop, budget/max-steps guardrails, reference-by-ID redacted artifacts, and default-deny `ToolExecutor` persisted in `tool_audit_logs`.
  - Verified with `.venv\Scripts\python.exe -m pytest -v` against live `agent_hub_db` (`12 passed` across `test_providers.py`, `test_orchestrator_e2e.py`, and `test_api_fastapi.py`).
- **Dependencies**: `AI-03`, `AI-04`. | **Status**: `ACCEPTED` (pushed `96c2837` on `ai-hub`)

### AI-06 — CloudForge Agent Hub UI MVP
- **Objective**: Build the decoupled `apps/agent-hub/` Next.js console for Agent Registry, Skills Registry, MCP Registry, Workflow Manager/History, and Approval Center.
- **Progress**:
  - Built independent Next.js 15 App Router console `apps/agent-hub/` (port `3001`) strictly decoupled from `apps/web/`, communicating with `services/agent-hub-api` via same-origin allowlisted BFF route `/api/hub/[...path]` (`isAllowedHubPath` blocking unallowlisted routes, unsupported methods, and `..` traversals with HTTP `403`).
  - Implemented all 5 Release 1 MVP views: Workflow Manager (`/`, `/workflows/[id]` with checkpoint timeline, execution contracts, non-overlapping file ownership, artifact modal inspector, Start/Resume/Cancel controls), Approval Center (`/approvals` with `PLAN_APPROVAL`/`FINAL_ACCEPTANCE` & required audit comment), Agent Registry (`/agents`), Skills Registry (`/skills`), and MCP Registry (`/mcp`).
  - Verified with Vitest (`3` test files, `5 passed` across `allowlist.test.ts`, `approval-center.test.tsx`, `workflows-dashboard.test.tsx`), `next build` (`8/8` routes static/dynamic clean), `tsc --noEmit` (exit `0`), HTTP `200`/`403` proxy smoke checks, and live full-stack browser E2E against `agent-hub-api` + `agent_hub_db` (`COMPLETED` multi-agent workflow with zero console/API errors).
- **Dependencies**: `AI-05`. | **Status**: `ACCEPTED` (pushed `c16679a` on `ai-hub`)

### AI-07 — Governance & Agent Observability
- **Objective**: Implement golden eval datasets, Single vs Multi-Agent comparison reports, OpenTelemetry traces, token/cost telemetry, and security/redaction regression tests.
- **Progress**:
  - Added isolated `opentelemetry-sdk` instrumentation (`services/agent-hub-api/app/telemetry.py`, `WorkflowTracer`) emitting redacted workflow/agent spans, plus PostgreSQL aggregation (`get_telemetry_summary`) and API endpoints `GET /api/v1/telemetry/summary` & `GET /api/v1/workflows/{workflow_id}/traces`.
  - Created golden evaluation dataset `docs/ai/evals/golden-tasks.json` and runner `services/agent-hub-api/tests/eval_golden_suite.py`, producing `docs/ai/evals/golden-eval-report.md` (`5/5` cases passed under `MockModelProvider`).
  - Added security & redaction regression suite `tests/test_security_redaction_regression.py` verifying JWT, Bearer, DSN, AWS, Gemini, OpenAI secret masking, OTel span attribute redaction, path traversal/key-file blocking, and telemetry endpoints (`16 passed` pytest).
  - Added `/telemetry` Observability & Governance view in `apps/agent-hub/` (`TelemetryView`, allowlist updates, Vitest `5 passed`, `next build` `9/9` routes, `tsc --noEmit` exit `0`).
- **Dependencies**: `AI-05`, `AI-06`. | **Status**: `ACCEPTED` (pushed `24433f9` on `ai-hub`)

### AI-08 — Independent Cloud Deployment
- **Objective**: Deploy Agent Hub (`services/agent-hub-api`, `apps/agent-hub`, MCP servers, S3 artifacts, Secrets Manager) on AWS ECS independently from ClubHub business services.
- **Progress**:
  - Added multi-stage non-root Dockerfiles (`services/agent-hub-api/Dockerfile`, `apps/agent-hub/Dockerfile`) with `.dockerignore` files and `docker-compose.ai-hub.yml` connecting to shared `cloudforge_cloudforge-net`; verified `docker compose -f docker-compose.ai-hub.yml config -q` and built both `cloudforge/agent-hub-api:local` and `cloudforge/agent-hub-web:local` (exit `0`).
  - Created isolated Terraform 1.9+ AWS module (`infra/terraform/modules/agent-hub/`) defining Fargate ECS cluster/services, AES256 private S3 artifacts bucket with 90-day lifecycle, Secrets Manager slots (`gemini-api-key`, `database-url`), least-privilege IAM roles, CloudWatch log groups, and `aws_budgets_budget` alerts ($0 billable resources applied; live AWS `terraform apply` gated by Project Owner approval).
- **Dependencies**: `AI-07`, `M11`, `M12`. | **Status**: `ACCEPTED` (`a179ff6` on `ai-hub` — verified container images & AWS IaC; `terraform apply` awaits Project Owner AWS account & budget approval)
