# ClubHub — Domain Model (v3.0)

This document defines the domain principles, bounded contexts, state machines, and invariants for **ClubHub v3.0**.

---

## 1. Core Domain Design Principles

1. **Account and Member Are Independent**: An `Account` represents an authorized system operator; a `Member` represents a club member record. Members do not require accounts.
2. **Multi-Club Scoping**: Every operational aggregate belongs to a `club_id`.
3. **Database Ownership**: Each service owns its PostgreSQL database/schema; cross-service SQL access is forbidden.
4. **Historical Preservation**: Member status changes, department transfers, position appointments, event status changes, attendance corrections, and sync runs preserve immutable history.
5. **Untrusted External Sources**: Spreadsheets (Excel/CSV/Google Sheets) are external inputs—never blindly overwrite existing ClubHub records or auto-delete members when rows disappear upstream.
6. **Role ≠ Position**: Organizational `Position` (from `organization-service`) never implies system authorization `Role` (from `identity-service`).

---

## 2. Bounded Contexts & Domain Entities

### 2.1 Identity Domain (`identity-service`)
- **Entities**: `accounts`, `roles`, `permissions`, `role_permissions`, `account_club_roles`, `account_sessions`, `refresh_tokens`.
- **MVP System Roles**: `SUPER_ADMIN`, `CLUB_ADMIN`, `BOARD_MEMBER`, `DEPARTMENT_LEADER`.
- **Invariants**:
  - Normalized emails (`LOWER(TRIM(email))`) are unique across `accounts`.
  - Refresh tokens are stored strictly as SHA-256 hashes tied to a `token_family_id`; reuse of a revoked token revokes the entire family immediately.
  - Failed login attempts are tracked/rate-limited to mitigate brute-force attacks.
  - `SUPER_ADMIN` is platform-scoped (`club_id IS NULL`); `DEPARTMENT_LEADER` requires `(club_id, department_id)`.

### 2.2 Member Domain (`member-service`)
- **Entities**: `university_cohorts`, `club_cohorts`, `members`, `member_status_history`, `member_external_identifiers`, `member_import_records`.
- **Lifecycle Statuses**: `ACTIVE`, `SUSPENDED`, `ON_LEAVE`, `ALUMNI`, `INACTIVE`, `REJOINED`.
- **Invariants**:
  - `member_code` is unique per `club_id`.
  - Optional `account_id` is nullable and unique per `club_id` when linked.
  - Optional personal attributes (`date_of_birth`, `gender`, `hometown`) are collected only when required by the club.
  - Every lifecycle status change appends `member_status_history` atomically in the same transaction.
  - Members with operational history are never hard-deleted.

### 2.3 Spreadsheet Synchronization Domain (Module inside `member-service` for `M4`–`M5`)
- **Entities**: `data_sources`, `field_mappings`, `sync_runs`, `sync_run_items`, `external_record_links`, `sync_conflicts`.
- **Record Classification**: `NEW`, `UPDATED`, `UNCHANGED`, `DUPLICATE`, `CONFLICT`, `INVALID`, `ARCHIVED`.
- **Sync Run Statuses**: `PENDING`, `PROCESSING`, `COMPLETED`, `COMPLETED_WITH_ERRORS`, `FAILED`, `CANCELLED`.
- **Invariants**:
  - Never match records by `full_name` alone or auto-merge on email alone; rely on `member_code` and `external_record_links`.
  - Every sync requires a dry-run **preview** before confirmed execution.
  - Field-level discrepancies against ClubHub modifications produce `sync_conflicts` requiring manager decision—never silent overwrite.
  - Source rows deleted upstream mark the link (`missing_from_source`) rather than deleting the `Member`.

### 2.4 Organization Domain (`organization-service`)
- **Entities**: `clubs`, `departments`, `positions`, `member_department_assignments`, `member_position_appointments`.
- **Invariants**:
  - **Single Active Department**: At most one active `member_department_assignments` row (`end_date IS NULL`) per `(club_id, member_id)`.
  - **Position Scope Consistency**:
    - `CLUB` position → `department_id IS NULL`.
    - `DEPARTMENT` position → `department_id IS NOT NULL` within the same `club_id`.
  - Simultaneous `CLUB` and `DEPARTMENT` appointments are allowed.
  - Department transfers close the previous assignment and create the new one in a single transaction without mutating `university_cohort` or `club_cohort`.

### 2.5 Event Domain (`event-service`)
- **Entities**: `events`, `event_categories`, `event_participants`, `event_status_history`, `idempotency_keys`.
- **Event State Machine**: `DRAFT` → `PUBLISHED` | `CANCELLED`; `PUBLISHED` → `COMPLETED` | `CANCELLED`.
- **Invariants**:
  - Authorized managers register/update `event_participants` (no member account required).
  - **Zero Overselling**: `0 <= registered_count <= capacity`, enforced by atomic SQL updates and DB `CHECK` constraints.
  - **Business Uniqueness**: At most one active participant record per `(event_id, member_id)`.
  - **Request Idempotency**: Retries with the same `(club_id, scope, idempotency_key)` and payload hash replay the original response without duplicating capacity decrements/increments.

### 2.6 Attendance Domain (`attendance-service`)
- **Entities**: `attendance_sessions`, `attendance_records`, `attendance_change_history`.
- **Session State Machine**: `SCHEDULED` → `OPEN` → `CLOSED`.
- **Attendance Statuses**: `PRESENT`, `ABSENT`, `EXCUSED`.
- **Invariants**:
  - Admin-managed attendance only (no QR self-check-in in MVP).
  - At most one `attendance_records` row per `(session_id, member_id)` enforced by `UNIQUE(session_id, member_id)`.
  - Every record captures `recorded_by_account_id` and `recorded_at`; every status edit records `updated_by_account_id`, `updated_at`, reason, and appends an immutable `attendance_change_history` entry.

### 2.7 Audit Domain (`audit_logs` — shared module initially, extractable to `audit-service`)
- **Entities**: `audit_logs`.
- **Invariants**:
  - Append-only record of `actor_account_id`, `club_id`, `action`, `entity_type`, `entity_id`, `metadata` (JSONB), and `created_at`.
  - Never stores plaintext passwords, tokens, or unnecessary sensitive PII.
