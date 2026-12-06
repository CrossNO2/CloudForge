# ADR-0003: Next.js Admin Web Application Frontend (`apps/web`)

- **Status**: Accepted
- **Date**: 2026-12-06
- **Authors**: Project Owner, Antigravity (Orchestrator)

## Context

ClubHub v3.0 ([ADR-0002](./0002-v3-admin-first-pivot.md)) scoped the platform around real-world club administration for **CLB Vẽ — HAU** with admin-only access (`SUPER_ADMIN`, `CLUB_ADMIN`, `BOARD_MEMBER`, `DEPARTMENT_LEADER`). Up through `M4` and `M6`, the backend APIs for authentication, member lifecycle, spreadsheet synchronization, and organization hierarchy were delivered as Go microservices (`identity-service`, `member-service`, `organization-service`).

The Project Owner issued an official Architecture Review Addendum confirming that **ClubHub must be a complete web application with an administrative UI**, not solely headless backend APIs, and every screen must faithfully reflect backend contracts, validation constraints, and RBAC scopes.

## Decision

We will build a dedicated administrative web frontend under `apps/web/` with the following architecture and delivery plan:

### 1. Frontend Technology Stack
- **Framework**: Next.js (App Router) with strict TypeScript.
- **Styling & UI Components**: Tailwind CSS + `shadcn/ui`.
- **Forms & Client Validation**: React Hook Form + Zod schemas aligned with backend request validation.
- **API Integration & Server State**: Typed API client generated/maintained from OpenAPI contracts + TanStack Query for caching, mutations, and invalidation.
- **End-to-End Testing**: Playwright verifying critical administrative workflows and role-scoped access guards.

### 2. Product Scope (Admin-Only MVP)
- Serves exclusively administrative roles: `SUPER_ADMIN`, `CLUB_ADMIN`, `BOARD_MEMBER`, `DEPARTMENT_LEADER`.
- **Explicitly excluded**: No Member Portal, no public self-registration, and no member self-service portal.

### 3. UI Modules (Strict Backend Parity)
1. **Authentication** (`/login`, token refresh/logout, `/api/v1/auth/me` role & club context).
2. **Dashboard** (`GET /api/v1/clubs/{club_id}/dashboard/overview` real PostgreSQL aggregations).
3. **Member Management** (CRUD, cohort management, scoped search/filter/pagination, lifecycle state transitions + history).
4. **Spreadsheet Import & Sync** (data sources & mappings, `.csv`/`.xlsx` preview upload, field-level conflict resolution UI, idempotent confirm/cancel, `missing_from_source` visibility).
5. **Organization Management** (clubs for `SUPER_ADMIN`, departments, positions catalog, atomic assign/transfer, concurrent position appointments & revocation, member org history).
6. **Event Management** (`M7` event lifecycle, categories, admin-managed participant roster).
7. **Attendance Management** (`M8` multi-session attendance recording, bulk marking, status corrections with audit reasons).
8. **Audit & Reports** (`M9` queryable immutable operational audit logs and exportable views).
9. **Account & Permission Management** (`SUPER_ADMIN` / `CLUB_ADMIN` account creation, role grants/revocations, lockout visibility).

### 4. Delivery Sequence (`FE1`)
Per Project Owner direction, engineering proceeds in this order:
1. Complete Backend Release 2 services (**`M7`** Event Management → **`M8`** Attendance Management → **`M9`** Dashboard & Audit Log).
2. Build **`FE1` (`apps/web`)** across all 9 UI modules once the full Release 1 + Release 2 backend API surface is stable and documented in OpenAPI contracts.

## Alternatives Considered

1. **Client-only Vite + React SPA**: Simpler static hosting, but lacks Next.js App Router conventions, server-side route/auth boundary helpers, and cohesive full-stack TypeScript ergonomics. Rejected per Project Owner stack standard.
2. **Server-rendered Go `html/template` + HTMX inside each microservice**: Would scatter UI fragments across 5+ Go binaries or require an extra BFF layer, complicating shared state, rich interactive spreadsheet conflict tables, and component reuse. Rejected in favor of a single `apps/web` Next.js application.

## Consequences

### Positive
- Provides ClubHub stakeholders (**CLB Vẽ — HAU**) with a unified, type-safe admin dashboard matching every backend microservice boundary.
- OpenAPI-typed clients + Zod schemas enforce early contract parity between Go backends and TypeScript UI.
- Separating backend completion (`M7`–`M9`) before `FE1` avoids building UI against moving API schemas.

### Negative / Trade-offs
- Adds a Node.js/TypeScript build and Playwright runtime pipeline alongside the Go microservices.
- Requires keeping OpenAPI specifications synchronized whenever Go HTTP handlers change.

### Risks & Mitigations
- **API / UI Schema Drift**: Mitigated by maintaining OpenAPI contracts and typed client codegen before implementing each `apps/web` module.
- **Client-side RBAC Illusion**: Mitigated by enforcing all club/department permissions strictly on Go backends (`403 FORBIDDEN`) while mirroring UI visibility purely for UX clarity.
- **CORS & Cookie/Token Handling**: Mitigated by configuring explicit gateway/proxy routing or explicit CORS policies during `FE1` and `M10` (Docker Compose).
