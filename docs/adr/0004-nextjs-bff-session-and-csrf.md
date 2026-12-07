# ADR-0004: Next.js BFF Session Strategy, Token Lifecycle & CSRF Protection

- **Status**: Accepted
- **Date**: 2026-12-07
- **Authors**: Project Owner (Cross), Antigravity (Orchestrator)

## Context

In `FE1` ([ADR-0003](./0003-nextjs-admin-frontend.md)), `apps/web` initially stored JWT `access_token` and opaque `refresh_token` pairs in browser `localStorage` and forwarded `/api/v1/*` requests through static `next.config.ts` `rewrites()` (which froze backend service URLs at image build time).

Meanwhile, Go `identity-service` (`M2`) enforces strict refresh token rotation with `SELECT ... FOR UPDATE` and automatic family revocation (`TOKEN_REUSE_DETECTED`) whenever the same `refresh_token` is presented more than once. Storing tokens in `localStorage` exposes credentials to XSS and prevents server-side synchronization during concurrent refresh calls.

Per the Next.js BFF Architecture Review (`FE2`), the browser must never hold raw `access_token` or `refresh_token` values, and Next.js Route Handlers must serve as a strict Backend-for-Frontend (BFF) without duplicating domain logic or touching PostgreSQL.

## Decision

### 1. Session Strategy: Opaque `sid` HttpOnly Cookie + Server-Side `SessionStore` (Option A)
- The Next.js BFF issues an opaque, cryptographically random 256-bit session identifier (`sid`) stored in an `HttpOnly` browser cookie:
  - Production (HTTPS): `__Host-clubhub_sid` (`HttpOnly; Secure; SameSite=Lax; Path=/; Max-Age=604800`).
  - Local HTTP development: `clubhub_sid` (`HttpOnly; SameSite=Lax; Path=/; Max-Age=604800`).
- Token material (`access_token`, `refresh_token`, `access_expires_at`, `account`, `roles`, `active_club_id`) lives exclusively server-side in a pluggable `SessionStore`:
  - **Local Docker Compose**: `redis:7-alpine` (`RedisSessionStore`).
  - **Production AWS**: Amazon ElastiCache (Valkey/Redis) in private VPC subnets (`RedisSessionStore`).
  - **Unit/Component Tests**: `InMemorySessionStore`.
- Keys:
  - `sess:{sid}` — JSON session state with TTL matching `refreshTTL` (7 days / 168h).
  - `user_sessions:{account_id}` — Set/index of active `sid` values for bulk logout-all revocation.
  - `lock:refresh:{sid}` — Short-lived distributed lock (`SET ... NX PX 5000`) preventing concurrent refresh race conditions across multiple Next.js instances.

### 2. Single-Flight Token Refresh Lifecycle
- Before proxying a server-side request (or via `/api/auth/refresh`), if `access_token` is within a 30-second expiry buffer, the BFF acquires `lock:refresh:{sid}`:
  - **Lock winner**: calls `identity-service` `POST /api/v1/auth/refresh` once, updates `sess:{sid}` atomically, and releases the lock.
  - **Concurrent waiters**: poll/backoff briefly and re-read the updated `access_token` from `sess:{sid}` instead of re-sending the already-rotated `refresh_token`.
  - **Revocation / Reuse (`401`)**: deletes `sess:{sid}`, clears the browser cookie, and redirects the client to `/login`.

### 3. CSRF Defense-in-Depth & Same-Origin Topology
- `apps/web` and all BFF endpoints (`/api/auth/*`, `/api/v1/*`) are served on the **same origin** (`clubhub.example.com` in production, `http://localhost:3000` locally). CORS wildcard headers are never enabled.
- Every state-changing request (`POST`, `PATCH`, `PUT`, `DELETE`) arriving at Next.js Route Handlers enforces:
  1. `SameSite=Lax` on the session cookie.
  2. Strict `Origin` (or `Referer` fallback) validation against configured `APP_ORIGIN`.
  3. Custom header check (`X-Requested-With: ClubHub-BFF`) plus double-submit CSRF token validation (`clubhub_csrf` cookie matched against `X-CSRF-Token` header) on sensitive mutations.

### 4. Strict BFF Boundaries & Allowlist Proxy
- `/api/v1/[...resource]/route.ts` reads backend service base URLs (`IDENTITY_SERVICE_URL`, `MEMBER_SERVICE_URL`, `ORGANIZATION_SERVICE_URL`, `EVENT_SERVICE_URL`, `ATTENDANCE_SERVICE_URL`, `DASHBOARD_SERVICE_URL`) **exclusively at runtime** via Zod-validated server env (`src/lib/config/env.ts`), removing build-time `rewrites()` from `next.config.ts`.
- Requests are validated against an explicit route allowlist derived from `docs/api-contracts/openapi.yaml`, normalized against path traversal (`..`), attached with `Authorization: Bearer <access_token>` and `X-Request-ID`, and never log tokens or cookies.
- The BFF **never** connects to PostgreSQL, **never** overrides Go RBAC decisions, and **never** caches sensitive cross-tenant payloads in shared caches.

## Alternatives Considered

- **Option B — Stateless AES-256-GCM Encrypted Cookie Payload**: Avoids operating Redis/Valkey, but fails under multi-instance ECS deployments when two parallel dashboard API calls hit different containers while `access_token` is expired — both containers transmit the same old `refresh_token`, triggering `identity-service` `TOKEN_REUSE_DETECTED` and revoking the user's legitimate session. Immediate server-side revocation (`logout-all`) is also weak until JWT TTL expires. Rejected in favor of Option A.

## Consequences

### Positive
- Eliminates browser token exposure (`localStorage` / XSS vector removed completely).
- Prevents `TOKEN_REUSE_DETECTED` false positives under concurrent page loads across multiple ECS tasks.
- Decouples Docker/ECS image builds from backend DNS names (`next.config.ts` static `rewrites()` removed).

### Negative / Trade-offs
- Introduces Redis/Valkey as an operational dependency for the Next.js BFF tier (`redis:7-alpine` locally; ElastiCache/Valkey on AWS).
