# ClubHub — Domain Model

This document defines the five core **Bounded Contexts**, their entities, value objects, state machines, and mandatory domain invariants.

---

## 1. Cross-Cutting Domain Principles

1. **Multi-Club Tenancy**: `Club` is the primary tenant boundary. Every domain aggregate inside Member, Organization, Event, and Attendance belongs to a single `club_id`.
2. **Account ≠ Member**: An `Account` represents a login identity across the platform. A `Member` represents a person's membership record inside a specific `Club`. One `Account` may link to multiple `Member` records (across different clubs), and a `Member` record may exist prior to `Account` creation (`account_id` nullable).
3. **Role ≠ Position**:
   - `Role`: System authorization level (`SUPER_ADMIN`, `CLUB_ADMIN`, `BOARD_MEMBER`, `DEPARTMENT_LEADER`, `MEMBER`, `APPLICANT`) managed by **Identity Service**.
   - `Position`: Organizational title (e.g., *President*, *Treasurer*, *Tech Lead*) managed by **Organization Service**.
4. **Soft Lifecycle / Historical Preservation**: Members, department assignments, position appointments, and event registrations preserve full history rather than being hard-deleted.

---

## 2. Bounded Contexts & Invariants

### Context 1: Identity & Authorization (`identity-service`)
- **Entities**: `Account`, `RefreshToken`, `Role`, `Permission`, `AccountClubRole`.
- **Key Invariants**:
  - Email addresses are normalized (lowercase/trimmed) and globally unique per `Account`.
  - Passwords are stored strictly as cryptographic hashes; plaintext passwords never leave request parsing.
  - Refresh tokens are stored as cryptographic hashes (`token_hash`), tied to a `token_family_id` to detect reuse.
  - If a revoked refresh token is presented again, all active tokens in that `token_family_id` must be revoked immediately.
  - Role assignments bind `(account_id, role_id, club_id, optional department_id)`. `SUPER_ADMIN` is platform-scoped (`club_id IS NULL`); `DEPARTMENT_LEADER` requires `department_id`; club-level roles require `club_id`.

---

### Context 2: Member Management (`member-service`)
- **Entities**: `Member`, `UniversityCohort`, `ClubCohort`, `MemberStatusHistory`.
- **Lifecycle State Machine**:
  - Valid statuses: `ACTIVE`, `SUSPENDED`, `ON_LEAVE`, `ALUMNI`, `INACTIVE`, `REJOINED`.
  - Transitions:
    - `ACTIVE` → `SUSPENDED` | `ON_LEAVE` | `ALUMNI` | `INACTIVE`
    - `SUSPENDED` → `ACTIVE` | `INACTIVE`
    - `ON_LEAVE` → `ACTIVE` | `INACTIVE` | `ALUMNI`
    - `INACTIVE` → `REJOINED` | `ALUMNI`
    - `REJOINED` → `ACTIVE` | `SUSPENDED` | `ON_LEAVE` | `ALUMNI` | `INACTIVE`
    - `ALUMNI` → `REJOINED`
- **Key Invariants**:
  - `member_code` is unique within a `club_id`.
  - If linked, `account_id` is unique within a `club_id` (one account cannot own two member profiles in the same club).
  - `university_cohort_id` and `club_cohort_id` have independent lifecycles and remain immutable across department transfers.
  - Every status change appends an immutable `MemberStatusHistory` entry within the same DB transaction.

---

### Context 3: Organization Management (`organization-service`)
- **Entities**: `Club`, `Department`, `Position`, `MemberDepartmentAssignment`, `MemberPositionAssignment`.
- **Key Invariants**:
  - **Single Active Department**: For any `(club_id, member_id)`, at most **one** `MemberDepartmentAssignment` may have `ended_at IS NULL`.
  - **Transfer Atomicity**: Moving a member from Department A to Department B closes A (`ended_at = now()`) and inserts B (`started_at = now(), ended_at = NULL`) in one transaction.
  - **Position Scope Rule**:
    - `Position.scope = 'CLUB'` → `MemberPositionAssignment.department_id` MUST be `NULL`.
    - `Position.scope = 'DEPARTMENT'` → `MemberPositionAssignment.department_id` MUST NOT be `NULL` and must belong to the same `club_id`.
  - **Concurrent Positions Allowed**: A member may simultaneously hold an active `CLUB` position and an active `DEPARTMENT` position.
  - **Effective Time Bounds**: `ended_at IS NULL OR ended_at >= started_at`.

---

### Context 4: Event Management (`event-service`)
- **Entities**: `Event`, `EventRegistration`, `IdempotencyKey`.
- **Event State Machine**:
  - `DRAFT` → `PUBLISHED` | `CANCELLED`
  - `PUBLISHED` → `COMPLETED` | `CANCELLED`
  - `COMPLETED` and `CANCELLED` are terminal states.
- **Registration Statuses**: `REGISTERED`, `CANCELLED`.
- **Key Invariants**:
  - Only `PUBLISHED` events accept new registrations.
  - **Zero Overselling**: `0 <= registered_count <= capacity` at all times, enforced by atomic SQL update (`registered_count < capacity`) and DB `CHECK` constraint.
  - **Business Uniqueness**: At most one active (`REGISTERED`) registration per `(event_id, member_id)`.
  - **Request Idempotency**: Retrying a registration request with the same `(scope, idempotency_key)` and identical request payload hash returns the stored response without mutating `registered_count`. Reusing the same `Idempotency-Key` with a different payload returns `409 Conflict` (`IDEMPOTENCY_CONFLICT`).

---

### Context 5: Attendance Management (`attendance-service`)
- **Entities**: `AttendanceSession`, `QRToken`, `AttendanceRecord`.
- **Session State Machine**:
  - `SCHEDULED` → `OPEN` → `CLOSED` (also `SCHEDULED` → `CLOSED` if cancelled).
- **Check-in Methods**: `QR_SCAN`, `MANUAL`.
- **Key Invariants**:
  - Each session belongs to a single `(club_id, event_id)` and has explicit `starts_at < ends_at`.
  - QR tokens are opaque random secrets; only `token_hash` (e.g., SHA-256) is stored in PostgreSQL. **Zero PII** is embedded in the QR payload.
  - A QR token is valid only when: `revoked_at IS NULL`, `expires_at > now()`, and its parent session is `OPEN` within the allowed check-in window.
  - Rotating a QR token revokes the previous active token for that session and issues a new one.
  - **Duplicate Check-in Prevention**: At most one `AttendanceRecord` per `(session_id, member_id)`, enforced by a database `UNIQUE` constraint.
  - Manual attendance requires an authorized actor (`actor_account_id`) and a non-empty `note`/`reason`.
