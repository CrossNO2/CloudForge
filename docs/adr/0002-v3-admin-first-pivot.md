# ADR-0002: Pivot to v3.0 Admin-First Real-World Club Management Edition

- **Status**: Accepted (approved in v3.0 architecture review)
- **Date**: 2026-12-06
- **Authors**: Project Owner, Antigravity (Orchestrator)
- **Supersedes / Updates**: Initial v2.0 product scope in `PRD.md`, `DOMAIN_MODEL.md`, `SERVICE_BOUNDARIES.md`, `ERD.md`, `AUTHORIZATION_MATRIX.md`, `CORE_API_CONTRACTS.md`, and `MILESTONES.md`.

---

## Context

The initial v2.0 design modeled **ClubHub** as a hybrid platform with self-service member accounts, public self-registration, member event self-registration, and QR self-check-in attendance.

Upon validating real operational needs with the initial stakeholder (**CLB Vẽ — HAU**), several realities emerged:
1. Club operations are run by the executive board and department leaders, who currently manage everything in fragmented Excel/Google Sheets files.
2. Ordinary club members do **not** need login accounts, passwords, or a dedicated Member Portal in MVP—requiring every student to register an account creates adoption friction without solving the managers' core pain points.
3. Importing and safely synchronizing existing spreadsheets (Excel/CSV first, then Google Sheets) is a central product requirement rather than a minor utility.
4. Attendance is recorded directly by authorized managers (single/bulk/import) with correction auditability, rather than QR-based self-check-in.
5. Real operational visibility requires a **Management Dashboard** and **Audit Log** inside the main delivery roadmap (`M9`) rather than deferring them indefinitely.

---

## Decision

Adopt **ClubHub × CloudForge v3.0 (Real-World Club Management Edition)** with the following architectural changes:

1. **Admin-Only Internal System in MVP (No Member Portal)**:
   - System login is restricted to four administrative roles: `SUPER_ADMIN`, `CLUB_ADMIN`, `BOARD_MEMBER`, and `DEPARTMENT_LEADER`.
   - `Account` and `Member` remain strictly decoupled: a `Member` does not require an `Account`.
   - Public self-registration is removed from MVP; administrative accounts are provisioned by authorized admins (plus controlled initial `SUPER_ADMIN` bootstrap).
   - Login failure rate limiting / lockout and audit logging for security-sensitive actions are required in `identity-service`.
2. **Spreadsheet Synchronization as Core Module 3 (`M4` & `M5`)**:
   - Stage A/B (`M4`): Excel (`.xlsx`) and CSV parsing, column mapping, validation, duplicate/conflict detection, preview before commit, and non-destructive deletion policy.
   - Stage C (`M5`): Google Sheets API integration with manual/scheduled sync and sync run history.
   - Initially implemented as a bounded module inside `member-service` rather than a separate microservice, avoiding premature cross-service synchronization overhead.
3. **Admin-Managed Attendance (`M8`)**:
   - Remove QR self-check-in and dynamic QR token infrastructure from MVP.
   - Managers record attendance per session (`PRESENT`, `ABSENT`, `EXCUSED`, etc.) individually, in bulk, or via participant import, with mandatory audit trails (`attendance_change_history` and `audit_logs`) on updates/corrections.
4. **Admin-Managed Event Participation (`M7`)**:
   - Managers register/manage `event_participants` (without requiring member accounts), alongside `event_categories` and `event_status_history`, while retaining transactional capacity protection, duplicate prevention, and idempotency.
5. **Core Dashboard & Audit Log (`M9`) & Phased Real-World Release**:
   - Elevate Management Dashboard (real DB aggregations) and Audit Log into `M9` of the `M0`–`M15` roadmap.
   - Prioritize **Release 1** (`M2` + `M3` + `M4` + `M6`) so **CLB Vẽ — HAU** can begin real administrative use early.
6. **Resolved Cross-Cutting Boundaries (`D1`–`D4`)**:
   - **D1 (`current_department_id` Read-Projection)**: `organization_db.member_department_assignments` remains the single source of truth; `organization-service` notifies `member-service` via internal REST (and SQS later) to keep `member_db.members.current_department_id` updated for department-scoped queries without cross-DB access.
   - **D2 (Per-Service Local `audit_logs`)**: Each service owns a local append-only `audit_logs` table inside its own database (`identity_db.audit_logs` from `M2`, etc.) using one standardized schema, aggregated for management queries in `M9`.
   - **D3A (Deterministic MVP RBAC)**: Lock deterministic default permissions for the 4 administrative roles in MVP; defer per-account permission override tables until clubs demonstrate a need.
   - **D4 (Scoped Admin Provisioning Endpoints)**: Split `POST /api/v1/accounts` (`SUPER_ADMIN` only) from `POST /api/v1/clubs/{club_id}/admin-accounts` (`SUPER_ADMIN` / `CLUB_ADMIN` scoped strictly to `{club_id}`).

---

## Alternatives Considered

1. **Keep v2.0 Member Portal + QR Self-Check-In in MVP**
   - *Pros*: Showcases member-facing auth and QR token rotation flows earlier.
   - *Cons*: Solves an imaginary user flow for CLB Vẽ — HAU, delays spreadsheet synchronization (their #1 immediate pain point), and triples onboarding friction.
   - *Outcome*: Rejected; member-facing capabilities can be layered on later without redesigning core tables because `Account` and `Member` are already decoupled.
2. **Extract Spreadsheet Synchronization into a Dedicated `sync-service` from Day 1**
   - *Pros*: Isolates heavy file parsing workloads immediately.
   - *Cons*: Doubles cross-service network/consistency complexity when syncing directly against `members` and `member_external_identifiers`.
   - *Outcome*: Rejected for MVP; keep synchronization inside `member-service` (`M4`–`M5`) with clean internal module boundaries so it can be extracted later if throughput demands it.

---

## Consequences

### Positive
- Direct alignment with real stakeholder workflows (**CLB Vẽ — HAU**) and earlier real-world MVP delivery (`Release 1`).
- Simpler security surface in MVP (no public self-signup, smaller account population, stricter admin RBAC + lockout + audit).
- Preserves the Go + PostgreSQL + AWS/Terraform/Observability/SRE engineering depth of CloudForge.

### Negative / Trade-offs
- Existing WIP auth code on `feature/identity-service` (Slice 2 public `/api/v1/auth/register`) must be converted to an admin-only account creation endpoint, plus login lockout and audit logging added in `M2`.
- `member_db` schema grows to support external identifiers, sync runs, and conflict tracking.

### Risks & Mitigations
- **Risk**: Overwriting clean ClubHub member data during spreadsheet imports.
  - *Mitigation*: Mandatory preview step, field-level conflict detection (`CONFLICT`), and non-destructive deletion policy (mark missing from source instead of deleting members).
- **Risk**: Real student PII accidentally leaking into Git, logs, or AI tools during development.
  - *Mitigation*: Enforce synthetic/anonymized datasets in dev/test and strict log redaction.
