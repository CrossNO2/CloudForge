# CloudForge PostgreSQL Engineering Standards

## 1. Service Database Isolation
Each microservice owns its logical database with dedicated credentials:
- `identity_db`: `accounts`, `refresh_tokens`, `account_sessions`, `roles`, `permissions`, `role_permissions`, `account_club_roles`, `audit_logs`
- `member_db`: `university_cohorts`, `club_cohorts`, `members`, `member_status_history`, sync tables, `audit_logs`
- `organization_db`: `clubs`, `departments`, `positions`, `member_department_assignments`, `member_position_appointments`, `audit_logs`
- `event_db`: `events`, `event_categories`, `event_participants`, `event_status_history`, `idempotency_keys`, `audit_logs`
- `attendance_db`: `attendance_sessions`, `attendance_records`, `attendance_change_history`, `audit_logs`
- Planned (`AI-05`): `agent_hub_db` (completely isolated from ClubHub DBs)

## 2. Migration & `schema_migrations` Discipline
- `golang-migrate` maintains one row in `schema_migrations (version, dirty)`.
- Never mutate `000001` or `000002` after merge; live rollbacks require an explicit down-migration or forward compensating migration.
- Check `infra/postgres/migrate-all.sh` whenever bootstrapping or upgrading Compose DBs.

## 3. Domain Invariants Enforced in SQL
- Single active department per member per club: partial unique index `WHERE end_date IS NULL`.
- Duplicate-safe attendance: `UNIQUE (session_id, member_id)`.
- Refresh token reuse detection: `SELECT ... FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE`.
- Non-destructive member sync: preserve existing rows and flag `missing_from_source = TRUE` instead of `DELETE`.
