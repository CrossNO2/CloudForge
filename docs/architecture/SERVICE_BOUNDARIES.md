# ClubHub — Service Boundaries & Communication Architecture (v3.0)

This document defines service ownership, data isolation rules, and inter-service flows for **ClubHub v3.0**.

---

## 1. Service Ownership Matrix

| Service | Owned Database | Owned Entities | Primary Responsibilities |
|---|---|---|---|
| `identity-service` | `identity_db` | `accounts`, `refresh_tokens`, `account_sessions`, `roles`, `permissions`, `role_permissions`, `account_club_roles` | Admin authentication, bcrypt hashing, JWT issuance, refresh rotation/revocation, login failure throttling, admin-managed account creation, RBAC & scopes. |
| `member-service` *(includes Sync module in `M4`–`M5`)* | `member_db` | `university_cohorts`, `club_cohorts`, `members`, `member_status_history`, `member_external_identifiers`, `member_import_records`, `data_sources`, `field_mappings`, `sync_runs`, `sync_run_items`, `external_record_links`, `sync_conflicts` | Member profiles, lifecycle history, search/pagination, Excel/CSV & Google Sheets sync (preview, conflict detection, non-destructive deletion). |
| `organization-service` | `organization_db` | `clubs`, `departments`, `positions`, `member_department_assignments`, `member_position_appointments` | Club/department structure, position catalog, single-active-department enforcement, transfer & appointment history. |
| `event-service` | `event_db` | `events`, `event_categories`, `event_participants`, `event_status_history`, `idempotency_keys` | Event lifecycle, categories, admin-managed participant registration/removal, capacity safety, idempotency. |
| `attendance-service` | `attendance_db` | `attendance_sessions`, `attendance_records`, `attendance_change_history` | Multi-session attendance recorded by managers (single/bulk/import), unique `(session_id, member_id)`, correction audit trail. |
| `audit` *(per-service local table → aggregated in `M9`)* | `audit_logs` (in each service DB) | `audit_logs` | Immutable operational audit records stored locally inside each service's own database (zero cross-DB writes), aggregated in `M9`. |
| `Next.js BFF (apps/web)` | Redis / Valkey *(ephemeral BFF sessions only)* | `sess:{sid}`, `user_sessions:{account_id}`, `lock:refresh:{sid}` | Browser-facing admin UI, `HttpOnly` cookie session management, CSRF validation, allowlisted server-to-server API proxy, single-flight token refresh. **Never accesses PostgreSQL directly and never overrides Go RBAC.** |

> **Incremental Boundary Note**: Spreadsheet Synchronization starts inside `member-service`. Audit logs use one standardized append-only `audit_logs` table inside each service's own database (`identity_db.audit_logs` from `M2`, etc.) to avoid cross-database writes, and are aggregated for management reporting in `M9`. Either module may be extracted into an independent service later only when operational throughput or scaling proves it necessary.

---

## 2. Strict Boundary Rules

1. **Zero Cross-Service Database Access**: Dedicated credentials per service database; cross-service references (`club_id`, `account_id`, `member_id`, `event_id`, `department_id`) are stored as logical UUIDs.
2. **Backend-Enforced Scopes**: Every service validates the verified admin JWT (`club_id`, optional `department_id`, role permissions) on the backend.
3. **Department Read-Projection (`organization-service` → `member-service`)**:
   - `organization_db.member_department_assignments` is the single source of truth for department membership.
   - On assignment or transfer, `organization-service` notifies `member-service` via an internal REST call (and SQS domain event later) to update the `members.current_department_id` read-projection in `member_db`, enabling department-scoped filtering without cross-database queries.
4. **Synchronous REST First, Async Later (`M10+`)**: Cross-service validations use REST/JSON with timeouts and context deadlines; AWS SQS + Outbox/Inbox are introduced only when asynchronous workloads justify them.

---

## 3. Core Sequence Diagrams

### 3.1 Admin Login & Scoped Request Authorization (Next.js BFF + Go Services)

```mermaid
sequenceDiagram
    autonumber
    actor Admin as "Authorized Manager (Browser)"
    participant BFF as "Next.js BFF (Route Handlers)"
    participant Store as "Redis Session Store"
    participant Identity as "Identity Service"
    participant Target as "Target Service (e.g. Member / Event)"
    participant TargetDB as "Target DB (PostgreSQL)"

    Admin->>BFF: POST /api/auth/login (email, password, Origin check)
    BFF->>Identity: POST /api/v1/auth/login
    Identity->>Identity: Check lockout/rate limit & verify password
    Identity-->>BFF: 200 OK (access_token JWT + refresh_token + account/roles)
    BFF->>Store: Save sess:{sid} (tokens + account + roles)
    BFF-->>Admin: 200 OK (account/roles) + Set-Cookie: clubhub_sid (HttpOnly, SameSite=Lax)

    Admin->>BFF: GET /api/v1/clubs/{club_id}/members (Cookie: sid)
    BFF->>Store: Read sess:{sid} (+ distributed lock refresh if JWT expired)
    BFF->>Target: GET /api/v1/clubs/{club_id}/members (Bearer JWT, X-Request-ID)
    Target->>Target: Verify JWT, role permission, club_id & department_id scope
    alt Unauthorized scope or cross-club access
        Target-->>BFF: 403 Forbidden (FORBIDDEN + request_id)
        BFF-->>Admin: 403 Forbidden
    else Authorized
        Target->>TargetDB: SELECT ... WHERE club_id = $1 ...
        TargetDB-->>Target: Scoped records
        Target-->>BFF: 200 OK (paginated data)
        BFF-->>Admin: 200 OK (tokens stay server-side)
    end
```

### 3.2 Admin-Managed Event Participation with Capacity & Idempotency

```mermaid
sequenceDiagram
    autonumber
    actor Manager as "Board / Dept Leader"
    participant EventSvc as "Event Service"
    participant MemberSvc as "Member Service"
    participant EventDB as "event_db (PostgreSQL)"

    Manager->>EventSvc: POST /api/v1/clubs/{club_id}/events/{event_id}/participants (member_id, Idempotency-Key)
    EventSvc->>EventSvc: Verify JWT + scope (club_id / department_id)
    EventSvc->>EventDB: Check idempotency_keys for (club_id, scope, key)
    alt Existing key with matching payload hash
        EventDB-->>EventSvc: Cached response
        EventSvc-->>Manager: Return cached response
    else Existing key with different payload hash
        EventSvc-->>Manager: 409 Conflict (IDEMPOTENCY_CONFLICT)
    else New Idempotency-Key
        EventSvc->>MemberSvc: Verify member belongs to club_id & is ACTIVE
        MemberSvc-->>EventSvc: 200 OK
        EventSvc->>EventDB: BEGIN TRANSACTION
        EventSvc->>EventDB: INSERT INTO event_participants ... (UNIQUE active check)
        EventSvc->>EventDB: UPDATE events SET registered_count = registered_count + 1 WHERE id = $1 AND status = 'PUBLISHED' AND registered_count < capacity
        alt Capacity exhausted or event not published
            EventSvc->>EventDB: ROLLBACK
            EventSvc-->>Manager: 409 Conflict (CAPACITY_EXHAUSTED)
        else Success
            EventSvc->>EventDB: Save idempotency_keys + COMMIT
            EventSvc-->>Manager: 201 Created (participant record)
        end
    end
```

### 3.3 Spreadsheet Sync Workflow (Preview → Conflict Check → Confirm)

```mermaid
sequenceDiagram
    autonumber
    actor Manager as "Club Admin / Board"
    participant MemberSvc as "Member Service (Sync Module)"
    participant MemberDB as "member_db (PostgreSQL)"

    Manager->>MemberSvc: POST /api/v1/clubs/{club_id}/sync/imports/preview (file + column mapping)
    MemberSvc->>MemberDB: Match by member_code & external_record_links
    MemberSvc->>MemberSvc: Classify rows (NEW, UPDATED, UNCHANGED, DUPLICATE, CONFLICT, INVALID)
    MemberSvc-->>Manager: 200 OK (sync_run_id in PENDING + preview summary + conflicts)

    Manager->>MemberSvc: POST /api/v1/clubs/{club_id}/sync/runs/{sync_run_id}/confirm (conflict resolutions)
    MemberSvc->>MemberDB: BEGIN TRANSACTION (upsert NEW/resolved rows, flag missing_from_source, never auto-delete)
    MemberDB-->>MemberSvc: COMMIT (COMPLETED / COMPLETED_WITH_ERRORS)
    MemberSvc-->>Manager: 200 OK (sync run report)
```

### 3.4 Admin-Managed Attendance & Correction Audit Trail

```mermaid
sequenceDiagram
    autonumber
    actor Manager as "Authorized Manager"
    participant AttSvc as "Attendance Service"
    participant AttDB as "attendance_db (PostgreSQL)"

    Manager->>AttSvc: POST /api/v1/clubs/{club_id}/events/{event_id}/attendance-sessions/{session_id}/records/bulk
    AttSvc->>AttSvc: Verify JWT & attendance permission
    AttSvc->>AttDB: BEGIN TRANSACTION -> UPSERT/INSERT attendance_records (UNIQUE session_id, member_id)
    AttDB-->>AttSvc: COMMIT
    AttSvc-->>Manager: 200 OK (recorded summary)

    Manager->>AttSvc: PATCH /api/v1/clubs/{club_id}/attendance-records/{record_id} (status, reason)
    AttSvc->>AttDB: BEGIN TRANSACTION -> Update status + INSERT attendance_change_history + COMMIT
    AttDB-->>AttSvc: Updated record
    AttSvc-->>Manager: 200 OK (updated record + audit reference)
```

---

## 4. Planned AI Engineering Boundary (Hybrid Agent Hub — `AI-01`–`AI-08`)

Per [ADR-0007](../adr/0007-hybrid-ai-agent-hub-architecture.md) and [ADR-0008](../adr/0008-mcp-security-and-orchestration-governance.md), CloudForge's AI platform introduces a strictly isolated boundary outside ClubHub's runtime path:

| Component | Owned Storage | Primary Responsibilities | Hard Boundary Rules |
|---|---|---|---|
| `services/agent-hub-api` *(Python FastAPI, `AI-05`)* | `agent_hub_db` (PostgreSQL) + Local FS / S3 artifacts | Control plane & runtime: Agent/Skill/MCP registries, Google Gemini + Mock provider adapter, explicit workflow state machine, checkpoints, HITL approvals, telemetry. | **Zero write access** to `identity_db`, `member_db`, `organization_db`, `event_db`, `attendance_db`; zero ClubHub business logic. |
| `services/mcp-servers` *(Official Python MCP SDK, `AI-03`)* | None (stateless read-only connectors) | `mcp-repo-reader` (allowlisted `REPO_ROOT` files) and `mcp-postgres-inspector` (dev schema/migrations via `READ ONLY` role + 3s timeout). | **Default deny**, no unrestricted shell or SQL mutations, no `.env*`/secrets access, no production DB access. |
| `apps/agent-hub` *(Independent Next.js UI, `AI-06`)* | Client session / BFF (isolated from ClubHub `apps/web`) | Developer/engineer console for workflows, execution traces, registries, and approval gates. | Completely separated from ClubHub's `apps/web` admin portal and ClubHub user authentication. |
| `skills/` *(Repo-local markdown specs, `AI-02`)* | Versioned in Git | Modular engineering skills (`go-backend-engineering`, `nextjs-frontend-engineering`, `database-engineering`, `security-review`) + eval suites. | Domain-referenced only; must never embed secrets or bypass backend authorization rules. |

> **Runtime Independence**: ClubHub (`apps/web` and all 6 Go services) has **zero runtime dependency** on Agent Hub. If Agent Hub is stopped or undeployed, ClubHub operates identically without degradation.
