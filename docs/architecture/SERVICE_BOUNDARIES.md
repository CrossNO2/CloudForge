# ClubHub — Service Boundaries & Communication Architecture

This document defines the ownership boundaries, data isolation rules, and interaction flows across the five core ClubHub services.

---

## 1. Service Ownership Matrix

| Service | Owned Database | Owned Entities | Primary Responsibilities |
|---|---|---|---|
| `identity-service` | `identity_db` | `accounts`, `refresh_tokens`, `roles`, `permissions`, `role_permissions`, `account_club_roles` | Authentication, password hashing, JWT issuance, refresh token rotation/revocation, RBAC & scope resolution. |
| `member-service` | `member_db` | `university_cohorts`, `club_cohorts`, `members`, `member_status_history` | Member profiles, lifecycle state transitions, cohort tracking, search/pagination, status audit trail. |
| `organization-service` | `organization_db` | `clubs`, `departments`, `positions`, `member_department_assignments`, `member_position_assignments` | Club & department structure, position catalog, department transfers, appointments & org history. |
| `event-service` | `event_db` | `events`, `event_registrations`, `idempotency_keys` | Event lifecycle, capacity-safe registration, cancellation, idempotency enforcement. |
| `attendance-service` | `attendance_db` | `attendance_sessions`, `qr_tokens`, `attendance_records` | Session lifecycle, dynamic QR token generation/rotation/revocation, check-in validation, duplicate prevention. |

---

## 2. Strict Boundary Rules

1. **Zero Cross-Service Database Access**:
   - Even when multiple logical databases run on a single PostgreSQL server in early environments, each service uses dedicated database credentials with privileges restricted strictly to its own database/schema.
   - Foreign keys never cross database boundaries; cross-service references (`club_id`, `account_id`, `member_id`, `event_id`, `department_id`) are stored as logical UUIDs.
2. **Backend-Enforced Multi-Club Isolation**:
   - Every service verifies the caller's JWT (or introspected/signed claims) and checks that the requested `club_id` (and `department_id` when applicable) matches the caller's authorized scope.
   - `club_id` inside request bodies is never trusted as proof of authorization.
3. **Synchronous First (`M2`–`M6`), Asynchronous Later (`M7`)**:
   - Initial cross-service lookups (e.g., verifying a `member_id` belongs to a `club_id` and is `ACTIVE`, or verifying an `event_id` exists) use REST/JSON over HTTP with explicit timeouts and context deadlines.
   - Asynchronous messaging (**AWS SQS + DLQ + Outbox/Inbox**) is deferred to `M7` for decoupled workflows (e.g., notifications, analytics, read-model synchronization) where eventual consistency is appropriate.

---

## 3. Core Sequence Diagrams

### 3.1 Authenticated Request & Club-Scoped Authorization Flow

```mermaid
sequenceDiagram
    autonumber
    actor Client
    participant Identity as "Identity Service"
    participant Target as "Target Service (e.g. Member / Event)"
    participant TargetDB as "Target DB (PostgreSQL)"

    Client->>Identity: POST /api/v1/auth/login (email, password)
    Identity-->>Client: 200 OK (access_token JWT + refresh_token)
    Client->>Target: GET /api/v1/clubs/{club_id}/members (Bearer JWT, X-Request-ID)
    Target->>Target: Verify JWT signature, expiry, and club_id scope
    alt Missing or cross-club scope
        Target-->>Client: 403 Forbidden (FORBIDDEN + request_id)
    else Authorized
        Target->>TargetDB: SELECT ... WHERE club_id = $1 ...
        TargetDB-->>Target: Scoped rows
        Target-->>Client: 200 OK (paginated data)
    end
```

### 3.2 Concurrent Event Registration with Idempotency & Atomic Capacity Check

```mermaid
sequenceDiagram
    autonumber
    actor Member
    participant EventSvc as "Event Service"
    participant MemberSvc as "Member Service"
    participant EventDB as "event_db (PostgreSQL)"

    Member->>EventSvc: POST /api/v1/clubs/{club_id}/events/{event_id}/registrations (Idempotency-Key)
    EventSvc->>EventSvc: Authenticate JWT & verify club_id + member_id
    EventSvc->>EventDB: Check idempotency_keys for (scope, key)
    alt Existing key with matching payload hash
        EventDB-->>EventSvc: Stored response
        EventSvc-->>Member: Return cached 201/200 response
    else Existing key with different payload hash
        EventSvc-->>Member: 409 Conflict (IDEMPOTENCY_CONFLICT)
    else New Idempotency-Key
        EventSvc->>MemberSvc: Verify member belongs to club_id & status is ACTIVE
        MemberSvc-->>EventSvc: 200 OK (active member)
        EventSvc->>EventDB: BEGIN TRANSACTION
        EventSvc->>EventDB: INSERT INTO event_registrations ... (UNIQUE active check)
        EventSvc->>EventDB: UPDATE events SET registered_count = registered_count + 1 WHERE id = $1 AND status = 'PUBLISHED' AND registered_count < capacity
        alt 0 rows updated (full or not published)
            EventSvc->>EventDB: ROLLBACK
            EventSvc-->>Member: 409 Conflict (CAPACITY_EXHAUSTED)
        else Duplicate active registration
            EventSvc->>EventDB: ROLLBACK
            EventSvc-->>Member: 409 Conflict (ALREADY_REGISTERED)
        else Success
            EventSvc->>EventDB: Save idempotency_keys + COMMIT
            EventSvc-->>Member: 201 Created (registration record)
        end
    end
```

### 3.3 QR Attendance Session Creation & Member Check-in

```mermaid
sequenceDiagram
    autonumber
    actor Manager as "Board / Dept Leader"
    actor Member
    participant AttSvc as "Attendance Service"
    participant AttDB as "attendance_db (PostgreSQL)"

    Manager->>AttSvc: POST /api/v1/clubs/{club_id}/events/{event_id}/attendance-sessions/{session_id}/open
    AttSvc->>AttDB: Update session status = 'OPEN', issue opaque token (store token_hash + expires_at)
    AttSvc-->>Manager: 200 OK (plaintext qr_token + expires_at; zero PII)

    Member->>AttSvc: POST /api/v1/clubs/{club_id}/attendance/check-in (qr_token, Bearer JWT)
    AttSvc->>AttSvc: Hash qr_token -> token_hash
    AttSvc->>AttDB: Validate token_hash (unrevoked, unexpired) & session OPEN within window
    alt Invalid / Expired / Revoked / Closed
        AttSvc-->>Member: 400/409/410 Error (INVALID_OR_EXPIRED_QR)
    else Valid Token & Session
        AttSvc->>AttDB: INSERT INTO attendance_records (session_id, member_id, ...)
        alt Unique constraint violation on (session_id, member_id)
            AttSvc-->>Member: 409 Conflict (ALREADY_CHECKED_IN)
        else Inserted
            AttSvc-->>Member: 201 Created (attendance_record)
        end
    end
```
