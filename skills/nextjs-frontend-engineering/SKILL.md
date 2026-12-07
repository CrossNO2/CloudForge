---
name: nextjs-frontend-engineering
version: 1.0.0
description: Build and test ClubHub Next.js App Router features, Server Components, BFF HttpOnly cookie sessions, CSRF protection, and OpenAPI types.
activation_conditions:
  - Next.js App Router page or Server Component
  - Next.js BFF Route Handler or CSRF check
  - OpenAPI TypeScript schema or React feature view
  - Vitest or Playwright E2E test
allowed_tags: [nextjs, typescript, react, bff, playwright, vitest]
---

## Required Context
- Frontend application under `apps/web/src/` (`app/(auth)/`, `app/(dashboard)/`, `app/api/`, `features/`, `lib/auth/`, `lib/api/`).
- [ADR-0004 BFF Session & CSRF](../../docs/adr/0004-nextjs-bff-session-and-csrf.md) and [OpenAPI Contract](../../docs/api-contracts/openapi.yaml).
- [ClubHub Next.js BFF Standards](references/clubhub-nextjs-bff-standards.md).

## Instructions
1. Keep browser-facing authentication strictly inside Next.js Route Handlers (`/api/auth/*`) backed by `HttpOnly` `sid` cookies + Redis `SessionStore` and single-flight refresh locking; never store JWTs or refresh tokens in `localStorage` or `sessionStorage`.
2. Route all client mutations/queries through `apiRequest()` to allowlisted `/api/v1/[...resource]` paths, attaching `X-Requested-With: ClubHub-BFF` and double-submit `X-CSRF-Token`.
3. Organize UI logic inside `src/features/<domain>/components/*-view.tsx` and hydrate initial state from `(dashboard)/**/page.tsx` Server Components via `getServerSession()` and `serverBackendFetch()`.
4. Keep `docs/api-contracts/openapi.yaml` synchronized and derive TypeScript interfaces in `src/lib/api/types.ts` via `npm run api:typegen` (`schema.d.ts`).
5. Maintain Vietnamese (`VI`) as default UI locale (`<html lang="vi">` and `LocaleProvider`) with working `VI/EN` and `Dark/Light` switchers.

## Expected Outputs
- Strongly typed Next.js Server Component pages, modular React feature views (`React Hook Form` + `Zod` + `TanStack Query`), updated OpenAPI schema + `schema.d.ts`, and passing Vitest + Playwright tests.

## Constraints
- Never expose backend service URLs (`*_SERVICE_URL`) at Next.js build time or via `NEXT_PUBLIC_*` variables.
- Never allow BFF Route Handlers to query PostgreSQL directly or bypass Go service RBAC checks.
- Preserve Edge runtime compatibility in `src/middleware.ts` (avoid importing Node-only modules such as `node:crypto`).

## Verification Checklist
- [ ] `npm run api:typegen` completes cleanly without drift.
- [ ] `npm run typecheck` (`tsc --noEmit`) passes with 0 errors.
- [ ] `npm test` (`vitest run`) passes all unit & component tests.
- [ ] `npm run build` and `npx playwright test` pass cleanly.

## References
- [ClubHub Next.js BFF Standards](references/clubhub-nextjs-bff-standards.md)
- [Feature View Component Skeleton](templates/feature-view.tsx.tmpl)
- [OpenAPI 3.1 Spec](../../docs/api-contracts/openapi.yaml)

## Examples
- See [Evaluation Tasks](evals/tasks.json) for representative App Router SSR, BFF CSRF allowlist, and E2E test tasks.
