# ADR-0006: Frontend Milestone Extension (`FE2`, `FE3`), Global Logout & Branch Synchronization

- **Status**: Accepted
- **Date**: 2026-12-07
- **Authors**: Project Owner (Cross), Antigravity (Orchestrator)

## Context

`M0`–`M4`, `M6`–`M10`, and `FE1` (`apps/web` MVP) are already marked `ACCEPTED` in [MILESTONES.md](../project/MILESTONES.md). Following the Next.js BFF Security & Architecture Review (`FE2`/`FE3`), two critical rules apply:
1. Existing `ACCEPTED` milestones (`M0`–`M4`, `M6`–`M10`, `FE1`) must keep their original IDs and acceptance records intact without rewriting history.
2. Additional frontend security, BFF session handling, OpenAPI contract generation, and automated testing must be tracked explicitly as forward milestones before production cloud deployment (`M11`).

Additionally, Git branch history currently has active Release 1–2 backend, frontend, and Compose work ahead on `backend` (`01ff7d4`), while `main` (`d58d672`), `frontend` (`6378093`), and `infrastructure` (`6378093`) remain at earlier points.

## Decision

### 1. Milestone Extensions (`FE2`, `FE3`)
- Keep `M0`–`M15` and `FE1` unchanged with their historical `ACCEPTED` commits.
- Introduce two sequential pre-cloud milestones blocking `M11`:
  - **`FE2` — Next.js BFF Security, Cookie Sessions & Server-Component Architecture**:
    - Implements [ADR-0004](./0004-nextjs-bff-session-and-csrf.md): `redis:7-alpine` in Docker Compose, `SessionStore` + single-flight refresh lock, `/api/auth/{login,logout,refresh,session}`, allowlisted runtime `/api/v1/[...resource]` proxy, CSRF protection, Server Components for dashboard layout & initial reads, feature-based folder organization (`src/features/*`), Vietnamese default UI (preserving `VI/EN` and `Dark/Light` switchers + JetBrains/reference visual layouts), and adding `POST /api/v1/auth/logout-all` to `identity-service`.
  - **`FE3` — OpenAPI Codegen, Vitest Unit/Component Suite & Security E2E Verification**:
    - Completes full request/response schemas in [openapi.yaml](../api-contracts/openapi.yaml), adds `openapi-typescript` generated types (`src/lib/api/schema.d.ts`), adds **Vitest** unit/component tests, and expands Playwright coverage to all 10 critical flows plus security assertions (zero `localStorage` tokens, `HttpOnly` cookie enforcement, CSRF rejection, RBAC isolation).
- Update `M11` dependencies from `M10` to `M10`, `FE2`, `FE3` so the first AWS deployment ships the hardened BFF rather than `localStorage` token storage.

### 2. Controlled Git Branch Alignment Policy
- Continue active pre-cloud work in feature slices off `backend`, committing locally and verifying before requesting Project Owner approval to push/merge.
- Only upon explicit Project Owner approval after `FE2`/`FE3` verification, fast-forward/merge `backend` cleanly into `main` so `main` reflects the complete local Release 2 + BFF platform prior to `M11`.

## Consequences

### Positive
- Preserves an honest, auditable record of `FE1` vs the hardened `FE2`/`FE3` BFF upgrades.
- Ensures AWS deployment (`M11`) and GitHub Actions (`M12`) enforce OpenAPI type sync, Vitest, Playwright security checks, and `HttpOnly` cookie sessions from day one.

### Negative / Trade-offs
- Defers `M11` cloud provisioning slightly until `FE2` and `FE3` security gates pass locally.
