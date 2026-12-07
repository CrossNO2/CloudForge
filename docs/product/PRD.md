# ClubHub — Product Requirements Document (PRD v3.0)

- **Document Version**: 3.0 — Real-World Club Management Edition
- **Product**: ClubHub (hosted & operated on CloudForge)
- **Initial Stakeholder**: CLB Vẽ — HAU
- **Status**: Draft (`M1` v3.0 Alignment)

---

## 1. Product Vision & Philosophy

### 1.1 What Is ClubHub?
ClubHub is an **internal management platform** built for the executive board and department leaders of a university club to replace scattered Excel files, Google Sheets, and manual records with a centralized, reliable system.

### 1.2 Admin-First Philosophy (Not a Social Network)
ClubHub is **not** a member-facing social network or self-service portal. **Club managers operate the system; club members are managed entities.**

Therefore, in MVP:
- Ordinary members are **not** required to register accounts or create passwords.
- There is **no Member Portal** and no member self-service profile editing.
- There is **no member mobile app** and **no QR self-check-in** in MVP.
- All authentication and administrative workflows focus on managers' operational needs.

---

## 2. System Users & Authorization

### 2.1 System Roles (Login Accounts in MVP)
Only authorized administrative users hold login accounts in MVP:

| Role | Scope | Responsibilities |
|---|---|---|
| `SUPER_ADMIN` | Platform-wide | Manages clubs, platform configuration, and initial `CLUB_ADMIN` onboarding. |
| `CLUB_ADMIN` | Single Club | Full administrative control over members, syncs, organization structure, events, attendance, reports, and club-level admin roles. |
| `BOARD_MEMBER` | Single Club | Club executive board member managing operational modules according to granted permissions. |
| `DEPARTMENT_LEADER` | Single Club + Assigned Department(s) | Views and updates members within assigned department(s), manages department events, and records attendance when permitted. |

> **MVP Exclusion**: `MEMBER` and `APPLICANT` do **not** have login accounts in MVP.

### 2.2 Authorization Model & Decoupled Identity
- **RBAC + Data Scope**: RBAC defines *which actions* a user can perform; Data Scope (`club_id`, optional `department_id`) defines *which records* they can access. Enforced strictly on the backend for every request.
- **Account ≠ Member**: `Account` is a system user; `Member` is a club member record. A `Member` does not have an `Account` by default. Optional linking can be added later without redesigning schemas.
- **Role ≠ Position**: Organizational titles (`Position`, e.g., *Trưởng ban Chuyên môn*) never implicitly grant system permissions (`Role`).

---

## 3. Core Product Modules

### Module 1 — Identity & Access Management (`identity-service` + Next.js BFF)
- **FR-1.1 Admin Login / Logout & Token Lifecycle**: Authenticate authorized accounts with bcrypt/Argon2id password verification, short-lived JWT access tokens, and rotating opaque refresh tokens (SHA-256 hashed in DB, family revocation on reuse). Browser sessions are mediated exclusively by the Next.js BFF using `HttpOnly` cookies backed by a server-side session store (zero `localStorage` tokens), supporting single-session logout and global `logout-all`.
- **FR-1.2 Admin-Managed Account Creation**: Authorized admins (`SUPER_ADMIN` / `CLUB_ADMIN`) provision and manage administrative accounts (plus controlled initial `SUPER_ADMIN` bootstrap). Public self-registration is disabled in MVP.
- **FR-1.3 Scoped RBAC**: Manage role and permission bindings scoped to `(account_id, club_id, optional department_id)`.
- **FR-1.4 Security Controls**: Failed-login rate limiting / temporary lockout, zero plaintext passwords, zero sensitive tokens in responses/logs, CSRF validation on cookie-authenticated mutations, and audit logging for logins, account creation, and role changes.
- **FR-1.5 UI Language & Preferences**: Vietnamese (`VI`) default administrative interface with optional English (`EN`) and Dark/Light theme switching.

### Module 2 — Member Management (`member-service`)
- **FR-2.1 Flexible Member Profiles**: Support `member_code`, `full_name`, `date_of_birth` (optional), `email`, `phone`, `gender` (optional), `hometown` (optional), `university_cohort`, `club_cohort`, `status`, `joined_at`, and current department reference. Only collect fields actually required by the club.
- **FR-2.2 Lifecycle Management (No Hard Delete)**: Statuses `ACTIVE`, `SUSPENDED`, `ON_LEAVE`, `ALUMNI`, `INACTIVE`, `REJOINED`. Members with history are never hard-deleted.
- **FR-2.3 Independent Cohorts**: `University Cohort` and `Club Cohort` evolve independently and remain unchanged across department transfers.
- **FR-2.4 Search, Filtering, Pagination & History**: Full club/department-scoped search, filter, bounded pagination, and chronological `member_status_history`.

### Module 3 — Spreadsheet Synchronization (`member-service` sync module)
- **FR-3.1 Supported Sources**:
  - Stage A/B (`M4`): Excel (`.xlsx`) and CSV uploads.
  - Stage C (`M5`): Google Sheets API (manual or scheduled sync using the approved Google Workspace auth method).
- **FR-3.2 Synchronization Workflow**: Select source → upload/connect sheet → map columns to ClubHub fields → validate & classify records (`NEW`, `UPDATED`, `UNCHANGED`, `DUPLICATE`, `CONFLICT`, `INVALID`, `ARCHIVED`) → **preview** changes → manager **confirms** → execute batch sync → record sync run history.
- **FR-3.3 Record Matching & Conflict Resolution**: Never match solely on `full_name` or auto-merge on email alone. Prioritize stable `member_code` and stored `external_record_id`. When source data conflicts with ClubHub edits, surface field-level conflicts (`sync_conflicts`) for manager resolution—never silently overwrite.
- **FR-3.4 Non-Destructive Deletion Policy**: Rows removed from external spreadsheets are **never auto-deleted** in ClubHub; they are flagged as missing from source for manager review.
- **FR-3.5 Sync History**: Track actor, source, `started_at`/`finished_at`, counts (read, created, updated, unchanged, errored, conflicted), and run status (`PENDING`, `PROCESSING`, `COMPLETED`, `COMPLETED_WITH_ERRORS`, `FAILED`, `CANCELLED`).

### Module 4 — Organization Management (`organization-service`)
- **FR-4.1 Departments & Positions**: Manage departments and position catalog (`CLUB` vs `DEPARTMENT` scope).
- **FR-4.2 Single Active Department Rule**: A member belongs to at most one active department per club at any time, protected by database partial unique index.
- **FR-4.3 Simultaneous Appointments & History**: Members may hold both a `CLUB` position and a `DEPARTMENT` position simultaneously; all transfers and appointments preserve full history.

### Module 5 — Event Management (`event-service`)
- **FR-5.1 Lifecycle & Categories**: Manage events (`DRAFT`, `PUBLISHED`, `CANCELLED`, `COMPLETED`), `event_categories`, and `event_status_history`.
- **FR-5.2 Admin-Managed Participation**: Authorized managers add/remove `event_participants` (without requiring member accounts), enforcing `capacity` limits, duplicate prevention, database transactions, concurrency safety, and request idempotency.

### Module 6 — Admin-Managed Attendance (`attendance-service`)
- **FR-6.1 Multi-Session Events**: Events can have multiple attendance sessions (e.g., Morning, Afternoon, Workshop).
- **FR-6.2 Direct Manager Recording**: Authorized managers search/list members and record attendance individually, in bulk, or via participant import (`PRESENT`, `ABSENT`, `EXCUSED`), capturing actor and timestamp.
- **FR-6.3 Duplicate Prevention & Audit Trail**: Enforce unique `(session_id, member_id)` per session and record every subsequent status correction in `attendance_change_history` and `audit_logs`.

### Module 7 — Management Dashboard & Reports (`M9`)
- **FR-7.1 Real Operational Metrics**: Total members, active members, breakdown by department and cohort, event counts, participation rates, and attendance summaries queried from live PostgreSQL data (no mock numbers after deployment).

### Module 8 — Audit Log (`M9`, security events from `M2`)
- **FR-8.1 Critical Action Auditing**: Record actor, action, `entity_type`, `entity_id`, timestamp, and sanitized change metadata for logins, admin account creation, role/permission changes, member CRUD, sync runs, department transfers, position appointments, event updates, and attendance edits. Never log passwords, tokens, or unnecessary PII.

---

## 4. Release Phasing & Stakeholder Validation

- **Release 1 (Initial Real-World MVP for CLB Vẽ — HAU)**: Admin login + RBAC (`M2`), Member list/CRUD/search/filter (`M3`), Excel/CSV import & sync (`M4`), Department management & assignments (`M6`).
- **Release 2 (Full Operations)**: Google Sheets sync (`M5`), Events (`M7`), Admin-managed Attendance (`M8`), Dashboard & Audit Log (`M9`).
- **Stakeholder Validation Gate**: Before production use with CLB Vẽ — HAU, confirm actual workflow, real spreadsheet columns, required personal fields, organizational structure, admin access list, retention expectations, and backup/restore procedures.

---

## 5. Non-Functional Requirements & Privacy

- **Multi-Club Isolation & Security**: Backend `club_id`/`department_id` enforcement, least-privilege IAM/DB credentials, encrypted transport/storage, and strict PII minimization.
- **Privacy in Development**: Never commit real member data to GitHub or pass real PII into unauthorized AI environments; use synthetic or anonymized datasets for dev and testing.
- **Concurrency & Data Integrity**: Transactional safety and PostgreSQL constraints prevent overselling, duplicate attendance, dual active departments, and silent sync overwrites.
- **Observability & Reliability**: Structured logs (`slog` with PII/token redaction), `/healthz` + `/readyz`, OpenTelemetry, Prometheus/Grafana, `k6` load testing, and tested backups.

---

## 6. Platform Boundary: ClubHub vs. CloudForge Hybrid Agent Hub

- **Distinct Products**: **ClubHub** (`apps/web` + 6 Go microservices) is strictly an internal operational web application for club executive boards and department leaders (starting with **CLB Vẽ — HAU**). **CloudForge Hybrid Agent Hub** (`apps/agent-hub` + `services/agent-hub-api`) is a separate, reusable AI engineering orchestration platform supporting software engineering workflows.
- **No Domain Coupling**: ClubHub business logic remains 100% inside the Go backend services (`identity`, `member`, `organization`, `event`, `attendance`, `dashboard`). Agent Hub never acts as an alternative ClubHub backend, never modifies ClubHub business databases directly, and never receives real club member PII in LLM contexts.
- **Independent Interface**: Agent Hub administration, registries, workflow runs, and human approvals live in an independent frontend application (`apps/agent-hub`), never inside ClubHub's `apps/web` navigation. See [ADR-0007](../adr/0007-hybrid-ai-agent-hub-architecture.md) and [AI_ENGINEERING_ROADMAP.md](../ai/AI_ENGINEERING_ROADMAP.md).
