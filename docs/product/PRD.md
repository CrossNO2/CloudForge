# ClubHub — Product Requirements Document (PRD)

- **Document Version**: 1.0
- **Product**: ClubHub (hosted & operated on CloudForge)
- **Status**: Draft (M1A System Design)

---

## 1. Vision & Problem Statement

University student clubs frequently rely on fragmented spreadsheets, chat groups, and paper attendance sheets to manage operations. This causes:
- Scattered and inconsistent member records across cohorts.
- Lost historical tracking of member status changes, department transfers, and leadership appointments.
- Manual event registrations with no concurrency protection against capacity overselling.
- Error-prone or easily forged manual attendance tracking.
- Lack of structured operational data for club governance.

**ClubHub** solves these problems with a multi-club-ready, cloud-native backend platform engineered on **CloudForge** for high concurrency, strict data integrity, and production reliability.

---

## 2. Target Personas & System Roles

| Role | Scope | Primary Responsibilities |
|---|---|---|
| `SUPER_ADMIN` | Platform-wide | Manages clubs, platform-level configuration, and cross-club administrative onboarding. |
| `CLUB_ADMIN` | Single Club | Full administrative control over all data, roles, members, organization structure, events, and attendance within their assigned club. |
| `BOARD_MEMBER` | Single Club | Club executive board member managing club-wide members, appointments, events, and attendance sessions. |
| `DEPARTMENT_LEADER` | Single Club + Assigned Department | Manages members and operational workflows scoped to their assigned department(s). |
| `MEMBER` | Single Club (Self) | Views own profile/history, browses published events, registers/cancels event participation, checks in via QR. |
| `APPLICANT` | Public / Applicant | Registers an account and views public club information or public events (future recruitment flows). |

> **Critical Rule**: System `Role` (authorization) is strictly decoupled from organizational `Position` (e.g., *Head of Technical Department*). Holding a `Position` never implicitly grants a `Role`.

---

## 3. Functional Requirements (MVP Scope)

### Module 1 — Identity & Authorization (`identity-service`)
- **FR-1.1 Account Registration & Login**: Users can register with email and password (Argon2id/bcrypt hash) and authenticate to receive a short-lived **JWT Access Token** and a **Refresh Token**.
- **FR-1.2 Refresh Token Rotation & Revocation**: Refreshing exchanges a valid refresh token for a new pair and invalidates the previous token. Reuse of a revoked refresh token revokes the active token family/session.
- **FR-1.3 Logout & Session Revocation**: Users and administrators can revoke active refresh sessions.
- **FR-1.4 Scoped RBAC**: Assign and revoke roles per `(account_id, club_id, optional department_id)`.
- **FR-1.5 Backend Enforcement**: All APIs authenticate JWTs and enforce role + `club_id` + `department_id` scope at the backend. Client-supplied `club_id` or role claims are never trusted blindly.

### Module 2 — Member Management (`member-service`)
- **FR-2.1 Member Profiles**: Store `member_code`, full name, email, optional phone number, minimal academic info, `university_cohort`, `club_cohort`, join date, and optional linked `account_id`.
- **FR-2.2 Lifecycle Management (No Hard Delete)**: Support lifecycle statuses: `ACTIVE`, `SUSPENDED`, `ON_LEAVE`, `ALUMNI`, `INACTIVE`, `REJOINED`. Members are never hard-deleted when leaving a club.
- **FR-2.3 Independent Cohorts**: Track `University Cohort` (e.g., `K2024`) and `Club Cohort` (e.g., `Club K2026`) independently; organizational transfers do not mutate either cohort.
- **FR-2.4 Status History**: Record every status change with timestamp, actor, previous status, new status, and reason.
- **FR-2.5 Search, Filtering & Pagination**: Query members within a club by status, university cohort, club cohort, name, or member code using bounded pagination.

### Module 3 — Organization Management (`organization-service`)
- **FR-3.1 Clubs & Departments**: Manage clubs and club departments with unique codes per club.
- **FR-3.2 Position Catalog**: Define organizational positions categorized by scope (`CLUB` or `DEPARTMENT`).
- **FR-3.3 Single Active Department Rule**: A member can belong to **at most one active department** in a club at any point in time. Transfers close the previous assignment (`ended_at`) and open the new one atomically.
- **FR-3.4 Simultaneous Appointments**: A member can simultaneously hold a `CLUB`-level position (e.g., *Club Secretary*, `department_id = NULL`) and a `DEPARTMENT`-level position (e.g., *Department Head*, `department_id != NULL`).
- **FR-3.5 Organizational History**: Preserve complete time-bounded history (`started_at`, `ended_at`) for all department transfers and position appointments.

### Module 4 — Event Management (`event-service`)
- **FR-4.1 Event Lifecycle**: Manage events through `DRAFT` → `PUBLISHED` → `COMPLETED` (or `CANCELLED`) with `capacity`, `registered_count`, start/end times, and visibility controls.
- **FR-4.2 Concurrent-Safe Registration**: Members can register for `PUBLISHED` events within capacity. Concurrent registration requests must **never** exceed `capacity` (zero overselling).
- **FR-4.3 Registration Cancellation**: Members can cancel active registrations, atomically decrementing `registered_count` and preserving registration history.
- **FR-4.4 Request Idempotency vs. Business Uniqueness**:
  - Retrying the same request with the same `Idempotency-Key` returns the original outcome without duplicate side effects.
  - A member cannot hold multiple active registrations for the same event regardless of `Idempotency-Key`.
- **FR-4.5 Registration Listing**: Authorized staff can list registrations with filtering and pagination.

### Module 5 — Attendance Management (`attendance-service`)
- **FR-5.1 Multi-Session Events**: An event may define multiple attendance sessions (e.g., Morning Check-in, Morning Check-out, Afternoon Check-in), each with session type, time window, and status (`SCHEDULED`, `OPEN`, `CLOSED`).
- **FR-5.2 Dynamic QR Token Lifecycle**: When an authorized manager opens a session, the backend generates a signed/opaque expiring QR token containing **zero PII**. Managers can rotate or revoke tokens at any time.
- **FR-5.3 QR Check-In Validation**: Validate that the token is active, unexpired, unrevoked, belongs to an `OPEN` session within its valid window, and matches an eligible member.
- **FR-5.4 Duplicate & Replay Prevention**: Enforce uniqueness on `(session_id, member_id)` at the database level so concurrent scans or replay attempts cannot produce duplicate attendance records.
- **FR-5.5 Manual Attendance Fallback**: Authorized managers can record manual attendance with an audit reason when QR scanning is unavailable.
- **FR-5.6 Realistic Guarantee Boundary**: QR check-in proves the request satisfied backend token, session, and identity checks; it does not physically verify in-person presence.

---

## 4. Non-Functional Requirements (NFRs)

| Category | Requirement |
|---|---|
| **Multi-Club Isolation** | Every club-scoped query must filter by verified `club_id`; cross-club access returns `403 Forbidden` or `404 Not Found`. |
| **Data Consistency** | Critical invariants (`capacity`, unique registration, unique `(session_id, member_id)`, single active department, position scope) enforced via PostgreSQL transactions and constraints. |
| **Concurrency** | Zero overselling and zero duplicate attendance under parallel bursts (verified via Go `-race` tests and `k6` load scenarios). |
| **Observability** | Structured JSON logs (`slog`) with `request_id`/`correlation_id` propagation, PII/token redaction, Prometheus metrics, and OpenTelemetry traces. |
| **Security** | Least privilege, Argon2id/bcrypt password hashing, short-lived JWTs, hashed refresh & QR tokens in DB, strict input validation, zero secrets in Git. |
| **Availability & Latency** | Target p95 API latency < 150ms under normal club load; `/healthz` and `/readyz` probes with graceful shutdown on `SIGINT`/`SIGTERM`. |
| **Data Minimization** | Collect only necessary personal information; never embed PII inside QR tokens or logs. |

---

## 5. Out of Scope for MVP (Deferred to `M13`)

- Recruitment pipeline (applications, interview rounds, scoring).
- Notification Service (email / push / in-app notifications).
- Activity & Contribution point scoring.
- Analytics & BI Dashboards.
- Dedicated Audit Service.
- Python MLOps workloads (attendance forecasting, engagement analysis).
