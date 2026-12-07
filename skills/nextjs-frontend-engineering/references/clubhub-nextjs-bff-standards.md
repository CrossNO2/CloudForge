# ClubHub Next.js & BFF Engineering Standards

## 1. Architecture & Route Layout (`apps/web/src`)
- **Route Groups**: `(auth)/login/page.tsx` (public) and `(dashboard)/layout.tsx` (protected by Edge `middleware.ts` + server cookie check) wrapping `<AdminShell>`.
- **Feature Modules**: `src/features/{auth,dashboard,members,imports,organization,events,attendance,audit,accounts}/` keep domain components, schemas, and hooks separated from generic `components/ui/*` primitives.

## 2. BFF Session, Cookies & CSRF Security
- Cookies: `clubhub_sid` / `__Host-clubhub_sid` (`HttpOnly`, `SameSite=Lax`, `Secure` in prod) + `clubhub_csrf` / `__Host-clubhub_csrf` (readable by same-origin JS for double-submit).
- `verifyCsrf(req, requireDoubleSubmit)` validates `Origin`/`Referer`, `X-Requested-With: ClubHub-BFF`, and timing-safe double-submit `X-CSRF-Token`.
- `resolveBackendTarget()` enforces strict route/method allowlists across the 6 Go services and blocks `/api/v1/auth/*`, `..`, `%2e%2e`, and backslashes.
- Runtime service URLs load dynamically in `src/lib/config/env.ts` (`process.env`) so a single Docker image works across dev and AWS ECS.

## 3. Contract Codegen & Automated Testing
- Run `npm run api:typegen` to regenerate `src/lib/api/schema.d.ts` from `docs/api-contracts/openapi.yaml`.
- Maintain Vitest (`tests/unit/*`, `tests/component/*`) and Playwright (`e2e/admin-workflows.spec.ts`, `e2e/security-gates.spec.ts`) gates before `M11` deployment.
