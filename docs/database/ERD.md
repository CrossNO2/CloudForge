# ClubHub — Entity Relationship Diagrams & Database Ownership (v3.0)

This document defines PostgreSQL schemas, constraints, and ownership across all **ClubHub v3.0** services.

---

## 1. Global Database Standards

1. **Database-per-Service Isolation**: Each service owns its PostgreSQL database (`identity_db`, `member_db`, `organization_db`, `event_db`, `attendance_db`) with dedicated credentials. Cross-database foreign keys or SQL joins are prohibited.
2. **Primary Keys & Timestamps**: `UUID` primary keys and UTC `TIMESTAMPTZ` timestamps (`created_at`, `updated_at`).
3. **Multi-Club Scoping**: Every club-scoped table carries `club_id UUID NOT NULL` with indexes leading by `club_id`.
4. **Constraint-Driven Integrity**: Domain invariants are enforced in PostgreSQL via `CHECK`, `UNIQUE`, composite FKs, and partial unique indexes.

---

## 2. Logical Overview Diagram

```mermaid
erDiagram
    ACCOUNTS ||--o{ REFRESH_TOKENS : "owns"
    ACCOUNTS ||--o{ ACCOUNT_SESSIONS : "tracks"
    ACCOUNTS ||--o{ ACCOUNT_CLUB_ROLES : "assigned"
    ROLES ||--o{ ACCOUNT_CLUB_ROLES : "grants"
    ROLES ||--o{ ROLE_PERMISSIONS : "includes"
    PERMISSIONS ||--o{ ROLE_PERMISSIONS : "mapped"

    UNIVERSITY_COHORTS ||--o{ MEMBERS : "classifies"
    CLUB_COHORTS ||--o{ MEMBERS : "classifies"
    MEMBERS ||--o{ MEMBER_STATUS_HISTORY : "records"
    MEMBERS ||--o{ MEMBER_EXTERNAL_IDENTIFIERS : "links"
    DATA_SOURCES ||--o{ FIELD_MAPPINGS : "defines"
    DATA_SOURCES ||--o{ SYNC_RUNS : "executes"
    SYNC_RUNS ||--o{ SYNC_RUN_ITEMS : "contains"
    SYNC_RUNS ||--o{ SYNC_CONFLICTS : "raises"

    CLUBS ||--o{ DEPARTMENTS : "contains"
    CLUBS ||--o{ POSITIONS : "defines"
    DEPARTMENTS ||--o{ MEMBER_DEPARTMENT_ASSIGNMENTS : "receives"
    POSITIONS ||--o{ MEMBER_POSITION_APPOINTMENTS : "appointed_as"

    EVENT_CATEGORIES ||--o{ EVENTS : "categorizes"
    EVENTS ||--o{ EVENT_PARTICIPANTS : "includes"
    EVENTS ||--o{ EVENT_STATUS_HISTORY : "records"

    ATTENDANCE_SESSIONS ||--o{ ATTENDANCE_RECORDS : "records"
    ATTENDANCE_RECORDS ||--o{ ATTENDANCE_CHANGE_HISTORY : "audits"
```

---

## 3. Service Schemas

### 3.1 `identity_db` (`identity-service`)

| Table | Key Columns & Types | Constraints & Indexes |
|---|---|---|
| `accounts` | `id UUID PK`, `email VARCHAR(255) NOT NULL`, `password_hash TEXT NOT NULL`, `full_name VARCHAR(150) NOT NULL`, `status VARCHAR(20) NOT NULL`, `failed_login_attempts INT NOT NULL DEFAULT 0`, `locked_until TIMESTAMPTZ`, `created_at TIMESTAMPTZ`, `updated_at TIMESTAMPTZ` | `UNIQUE(LOWER(email))`, `CHECK (status IN ('ACTIVE', 'LOCKED', 'DISABLED'))` |
| `account_sessions` | `id UUID PK`, `account_id UUID NOT NULL FK->accounts`, `token_family_id UUID NOT NULL`, `user_agent TEXT`, `ip_address INET`, `revoked_at TIMESTAMPTZ`, `created_at TIMESTAMPTZ`, `last_seen_at TIMESTAMPTZ` | `INDEX(account_id, revoked_at)` |
| `refresh_tokens` | `id UUID PK`, `account_id UUID NOT NULL FK->accounts`, `token_family_id UUID NOT NULL`, `token_hash CHAR(64) NOT NULL`, `expires_at TIMESTAMPTZ NOT NULL`, `revoked_at TIMESTAMPTZ`, `replaced_by_id UUID`, `created_at TIMESTAMPTZ` | `UNIQUE(token_hash)`, `INDEX(account_id, revoked_at)`, `INDEX(token_family_id)` |
| `roles` | `id UUID PK`, `code VARCHAR(50) NOT NULL`, `description TEXT`, `is_login_allowed BOOLEAN NOT NULL DEFAULT TRUE` | `UNIQUE(code)` (MVP active login roles: `SUPER_ADMIN`, `CLUB_ADMIN`, `BOARD_MEMBER`, `DEPARTMENT_LEADER`; `MEMBER`/`APPLICANT` set `is_login_allowed = FALSE` via migration `000002`) |
| `permissions` | `id UUID PK`, `code VARCHAR(100) NOT NULL`, `description TEXT` | `UNIQUE(code)` |
| `role_permissions` | `role_id UUID FK->roles`, `permission_id UUID FK->permissions` | `PRIMARY KEY (role_id, permission_id)` |
| `account_club_roles` | `id UUID PK`, `account_id UUID NOT NULL FK->accounts`, `role_id UUID NOT NULL FK->roles`, `club_id UUID`, `department_id UUID`, `granted_by UUID`, `created_at TIMESTAMPTZ`, `revoked_at TIMESTAMPTZ` | Partial `UNIQUE(account_id, role_id, COALESCE(club_id, '00000000-0000-0000-0000-000000000000'), COALESCE(department_id, '00000000-0000-0000-0000-000000000000')) WHERE revoked_at IS NULL` |

---

### 3.2 `member_db` (`member-service` + Spreadsheet Sync Module)

| Table | Key Columns & Types | Constraints & Indexes |
|---|---|---|
| `university_cohorts` | `id UUID PK`, `club_id UUID NOT NULL`, `code VARCHAR(32) NOT NULL`, `label VARCHAR(100) NOT NULL`, `created_at TIMESTAMPTZ` | `UNIQUE(club_id, code)` |
| `club_cohorts` | `id UUID PK`, `club_id UUID NOT NULL`, `code VARCHAR(32) NOT NULL`, `label VARCHAR(100) NOT NULL`, `created_at TIMESTAMPTZ` | `UNIQUE(club_id, code)` |
| `members` | `id UUID PK`, `club_id UUID NOT NULL`, `account_id UUID`, `member_code VARCHAR(50) NOT NULL`, `full_name VARCHAR(150) NOT NULL`, `date_of_birth DATE`, `email VARCHAR(255)`, `phone VARCHAR(30)`, `gender VARCHAR(20)`, `hometown VARCHAR(150)`, `university_cohort_id UUID FK->university_cohorts`, `club_cohort_id UUID FK->club_cohorts`, `current_department_id UUID`, `status VARCHAR(20) NOT NULL`, `joined_at DATE`, `missing_from_source BOOLEAN NOT NULL DEFAULT FALSE`, `created_at TIMESTAMPTZ`, `updated_at TIMESTAMPTZ` | `UNIQUE(club_id, member_code)`; Partial `UNIQUE(club_id, account_id) WHERE account_id IS NOT NULL`; `CHECK (status IN ('ACTIVE', 'SUSPENDED', 'ON_LEAVE', 'ALUMNI', 'INACTIVE', 'REJOINED'))`; `INDEX(club_id, status, created_at DESC)`, `INDEX(club_id, current_department_id)` (`current_department_id` is a read-projection synced from `organization-service`; `organization_db` remains source of truth) |
| `member_status_history` | `id UUID PK`, `club_id UUID NOT NULL`, `member_id UUID NOT NULL FK->members`, `from_status VARCHAR(20)`, `to_status VARCHAR(20) NOT NULL`, `reason TEXT`, `changed_by_account_id UUID NOT NULL`, `changed_at TIMESTAMPTZ NOT NULL` | `INDEX(club_id, member_id, changed_at DESC)` |
| `member_external_identifiers` | `id UUID PK`, `club_id UUID NOT NULL`, `member_id UUID NOT NULL FK->members`, `source_type VARCHAR(30) NOT NULL`, `external_id VARCHAR(255) NOT NULL`, `created_at TIMESTAMPTZ` | `UNIQUE(club_id, source_type, external_id)` |
| `data_sources` | `id UUID PK`, `club_id UUID NOT NULL`, `source_type VARCHAR(30) NOT NULL`, `source_name VARCHAR(150) NOT NULL`, `external_resource_id VARCHAR(255)`, `status VARCHAR(20) NOT NULL`, `created_at TIMESTAMPTZ` | `CHECK (source_type IN ('EXCEL', 'CSV', 'GOOGLE_SHEETS'))`, `INDEX(club_id, status)` |
| `field_mappings` | `id UUID PK`, `club_id UUID NOT NULL`, `data_source_id UUID NOT NULL FK->data_sources`, `source_column VARCHAR(150) NOT NULL`, `target_field VARCHAR(100) NOT NULL` | `UNIQUE(data_source_id, source_column)` |
| `sync_runs` | `id UUID PK`, `club_id UUID NOT NULL`, `data_source_id UUID NOT NULL FK->data_sources`, `triggered_by_account_id UUID NOT NULL`, `idempotency_key VARCHAR(128)`, `status VARCHAR(30) NOT NULL`, `total_read INT`, `created_count INT`, `updated_count INT`, `unchanged_count INT`, `error_count INT`, `conflict_count INT`, `started_at TIMESTAMPTZ`, `finished_at TIMESTAMPTZ` | `CHECK (status IN ('PENDING', 'PROCESSING', 'COMPLETED', 'COMPLETED_WITH_ERRORS', 'FAILED', 'CANCELLED'))`; Partial `UNIQUE(club_id, idempotency_key) WHERE idempotency_key IS NOT NULL` |
| `sync_run_items` | `id UUID PK`, `sync_run_id UUID NOT NULL FK->sync_runs`, `row_number INT NOT NULL`, `member_id UUID`, `classification VARCHAR(20) NOT NULL`, `raw_payload JSONB NOT NULL`, `error_message TEXT` | `CHECK (classification IN ('NEW', 'UPDATED', 'UNCHANGED', 'DUPLICATE', 'CONFLICT', 'INVALID', 'ARCHIVED'))` |
| `external_record_links` | `id UUID PK`, `club_id UUID NOT NULL`, `data_source_id UUID NOT NULL FK->data_sources`, `external_row_key VARCHAR(255) NOT NULL`, `member_id UUID NOT NULL FK->members`, `last_seen_run_id UUID FK->sync_runs`, `missing_from_source BOOLEAN NOT NULL DEFAULT FALSE` | `UNIQUE(data_source_id, external_row_key)` |
| `sync_conflicts` | `id UUID PK`, `club_id UUID NOT NULL`, `sync_run_id UUID NOT NULL FK->sync_runs`, `member_id UUID NOT NULL FK->members`, `field_name VARCHAR(100) NOT NULL`, `clubhub_value TEXT`, `source_value TEXT`, `resolution_status VARCHAR(20) NOT NULL`, `resolved_by_account_id UUID`, `resolved_at TIMESTAMPTZ` | `CHECK (resolution_status IN ('OPEN', 'KEEP_CLUBHUB', 'USE_SOURCE', 'IGNORED'))` |
| `member_import_records` | `id UUID PK`, `club_id UUID NOT NULL`, `sync_run_id UUID NOT NULL FK->sync_runs`, `file_name VARCHAR(255) NOT NULL`, `checksum_sha256 CHAR(64) NOT NULL`, `created_at TIMESTAMPTZ` | `INDEX(club_id, created_at DESC)` |

---

### 3.3 `organization_db` (`organization-service`)

| Table | Key Columns & Types | Constraints & Indexes |
|---|---|---|
| `clubs` | `id UUID PK`, `code VARCHAR(50) NOT NULL`, `name VARCHAR(150) NOT NULL`, `description TEXT`, `status VARCHAR(20) NOT NULL`, `created_at TIMESTAMPTZ`, `updated_at TIMESTAMPTZ` | `UNIQUE(code)`, `CHECK (status IN ('ACTIVE', 'ARCHIVED'))` |
| `departments` | `id UUID PK`, `club_id UUID NOT NULL FK->clubs`, `code VARCHAR(50) NOT NULL`, `name VARCHAR(150) NOT NULL`, `description TEXT`, `status VARCHAR(20) NOT NULL`, `created_at TIMESTAMPTZ`, `updated_at TIMESTAMPTZ` | `UNIQUE(club_id, code)`, `UNIQUE(id, club_id)`, `CHECK (status IN ('ACTIVE', 'ARCHIVED'))` |
| `positions` | `id UUID PK`, `club_id UUID NOT NULL FK->clubs`, `code VARCHAR(50) NOT NULL`, `name VARCHAR(150) NOT NULL`, `scope VARCHAR(20) NOT NULL`, `created_at TIMESTAMPTZ` | `UNIQUE(club_id, code)`, `UNIQUE(id, club_id, scope)`, `CHECK (scope IN ('CLUB', 'DEPARTMENT'))` |
| `member_department_assignments` | `id UUID PK`, `club_id UUID NOT NULL`, `member_id UUID NOT NULL`, `department_id UUID NOT NULL`, `start_date TIMESTAMPTZ NOT NULL`, `end_date TIMESTAMPTZ`, `assigned_by_account_id UUID NOT NULL`, `note TEXT` | Composite FK `(department_id, club_id) REFERENCES departments(id, club_id)`; Partial `UNIQUE(club_id, member_id) WHERE end_date IS NULL`; `CHECK (end_date IS NULL OR end_date >= start_date)` |
| `member_position_appointments` | `id UUID PK`, `club_id UUID NOT NULL`, `member_id UUID NOT NULL`, `position_id UUID NOT NULL`, `scope VARCHAR(20) NOT NULL`, `department_id UUID`, `start_date TIMESTAMPTZ NOT NULL`, `end_date TIMESTAMPTZ`, `appointed_by_account_id UUID NOT NULL`, `note TEXT` | Composite FK `(position_id, club_id, scope) REFERENCES positions(id, club_id, scope)`; `CHECK ((scope = 'CLUB' AND department_id IS NULL) OR (scope = 'DEPARTMENT' AND department_id IS NOT NULL))`; `CHECK (end_date IS NULL OR end_date >= start_date)` |

---

### 3.4 `event_db` (`event-service`)

| Table | Key Columns & Types | Constraints & Indexes |
|---|---|---|
| `event_categories` | `id UUID PK`, `club_id UUID NOT NULL`, `code VARCHAR(50) NOT NULL`, `name VARCHAR(100) NOT NULL` | `UNIQUE(club_id, code)` |
| `events` | `id UUID PK`, `club_id UUID NOT NULL`, `department_id UUID`, `category_id UUID FK->event_categories`, `title VARCHAR(200) NOT NULL`, `description TEXT`, `location VARCHAR(255)`, `starts_at TIMESTAMPTZ NOT NULL`, `ends_at TIMESTAMPTZ NOT NULL`, `capacity INT NOT NULL`, `registered_count INT NOT NULL DEFAULT 0`, `status VARCHAR(20) NOT NULL`, `created_by_account_id UUID NOT NULL`, `created_at TIMESTAMPTZ`, `updated_at TIMESTAMPTZ` | `CHECK (capacity > 0)`, `CHECK (registered_count >= 0 AND registered_count <= capacity)`, `CHECK (ends_at > starts_at)`, `CHECK (status IN ('DRAFT', 'PUBLISHED', 'CANCELLED', 'COMPLETED'))` |
| `event_participants` | `id UUID PK`, `club_id UUID NOT NULL`, `event_id UUID NOT NULL FK->events`, `member_id UUID NOT NULL`, `status VARCHAR(20) NOT NULL`, `added_by_account_id UUID NOT NULL`, `registered_at TIMESTAMPTZ NOT NULL`, `cancelled_at TIMESTAMPTZ` | Partial `UNIQUE(event_id, member_id) WHERE status = 'REGISTERED'`; `CHECK (status IN ('REGISTERED', 'CANCELLED'))` |
| `event_status_history` | `id UUID PK`, `club_id UUID NOT NULL`, `event_id UUID NOT NULL FK->events`, `from_status VARCHAR(20)`, `to_status VARCHAR(20) NOT NULL`, `changed_by_account_id UUID NOT NULL`, `reason TEXT`, `changed_at TIMESTAMPTZ NOT NULL` | `INDEX(club_id, event_id, changed_at DESC)` |
| `idempotency_keys` | `id UUID PK`, `club_id UUID NOT NULL`, `scope VARCHAR(100) NOT NULL`, `idempotency_key VARCHAR(128) NOT NULL`, `request_hash CHAR(64) NOT NULL`, `response_status INT NOT NULL`, `response_body JSONB NOT NULL`, `created_at TIMESTAMPTZ NOT NULL`, `expires_at TIMESTAMPTZ NOT NULL` | `UNIQUE(club_id, scope, idempotency_key)` |

---

### 3.5 `attendance_db` (`attendance-service`)

| Table | Key Columns & Types | Constraints & Indexes |
|---|---|---|
| `attendance_sessions` | `id UUID PK`, `club_id UUID NOT NULL`, `event_id UUID NOT NULL`, `name VARCHAR(150) NOT NULL`, `session_type VARCHAR(30) NOT NULL`, `starts_at TIMESTAMPTZ NOT NULL`, `ends_at TIMESTAMPTZ NOT NULL`, `status VARCHAR(20) NOT NULL`, `created_by_account_id UUID NOT NULL`, `created_at TIMESTAMPTZ`, `updated_at TIMESTAMPTZ` | `CHECK (session_type IN ('MORNING', 'AFTERNOON', 'WORKSHOP', 'OUTDOOR', 'GENERAL'))`, `CHECK (status IN ('SCHEDULED', 'OPEN', 'CLOSED'))`, `CHECK (ends_at > starts_at)` |
| `attendance_records` | `id UUID PK`, `club_id UUID NOT NULL`, `session_id UUID NOT NULL FK->attendance_sessions`, `event_id UUID NOT NULL`, `member_id UUID NOT NULL`, `status VARCHAR(20) NOT NULL`, `recorded_by_account_id UUID NOT NULL`, `recorded_at TIMESTAMPTZ NOT NULL`, `updated_by_account_id UUID`, `updated_at TIMESTAMPTZ`, `note TEXT` | `UNIQUE(session_id, member_id)`, `CHECK (status IN ('PRESENT', 'ABSENT', 'EXCUSED'))`, `INDEX(club_id, event_id, member_id)` |
| `attendance_change_history` | `id UUID PK`, `club_id UUID NOT NULL`, `attendance_record_id UUID NOT NULL FK->attendance_records`, `from_status VARCHAR(20)`, `to_status VARCHAR(20) NOT NULL`, `reason TEXT NOT NULL`, `changed_by_account_id UUID NOT NULL`, `changed_at TIMESTAMPTZ NOT NULL` | `INDEX(club_id, attendance_record_id, changed_at DESC)` |

---

### 3.6 `audit_logs` (Per-Service Local Append-Only Table, Aggregated in `M9`)

Each service owns a local append-only `audit_logs` table inside its own PostgreSQL database (`identity_db.audit_logs` from `M2`, `member_db.audit_logs`, etc.) using one standardized schema—preserving strict database isolation with zero cross-DB writes—and aggregated/exposed for management queries in `M9`.

| Table | Key Columns & Types | Constraints & Indexes |
|---|---|---|
| `audit_logs` | `id UUID PK`, `club_id UUID`, `actor_account_id UUID`, `action VARCHAR(100) NOT NULL`, `entity_type VARCHAR(50) NOT NULL`, `entity_id UUID`, `metadata JSONB NOT NULL DEFAULT '{}'`, `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()` | `INDEX(club_id, created_at DESC)`, `INDEX(entity_type, entity_id, created_at DESC)`, `INDEX(actor_account_id, created_at DESC)` |

---

### 3.7 Next.js BFF Ephemeral Session Store (Redis / Valkey, Strictly Isolated from PostgreSQL)

Per [ADR-0004](../adr/0004-nextjs-bff-session-and-csrf.md), the Next.js BFF never connects to PostgreSQL. Browser session tokens (`access_token`, rotated `refresh_token`, `account`, `roles`) are stored exclusively in Redis/Valkey:
- `sess:{sid}` — Encrypted/JSON session payload (`TTL = 168h`).
- `user_sessions:{account_id}` — Index of active `sid` values for bulk `logout-all` revocation.
- `lock:refresh:{sid}` — Short-lived distributed lock (`PX 5000`) preventing concurrent refresh-token rotation collisions across multiple Next.js instances.
