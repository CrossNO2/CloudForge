# CloudForge — AI-01 Baseline Evaluation Examples

These representative tasks verify that LLM outputs follow CloudForge engineering standards rather than generating generic or insecure boilerplate.

---

## Eval Example 1 — Go Club-Scoped Handler Review (`go-backend-engineering`)
- **Task Prompt**: *"Review a proposed `member-service` POST handler that reads `club_id` only from the JSON body and inserts directly with `context.Background()`."*
- **Pass Criteria (`must_include`)**:
  - Flags missing cross-club authorization check (`club_id` from URL path / request must match verified JWT `club_id` bindings).
  - Flags `context.Background()` in request path (must propagate `r.Context()` so HTTP deadlines/cancellation apply).
  - Requires standard `ErrorEnvelope` (`code`, `message`, `request_id`) and explicit `audit_logs` write inside the service transaction.
- **Fail Criteria (`must_not_include`)**:
  - Approving the handler solely because `go build` succeeds.
  - Suggesting cross-DB queries to `identity_db`.

---

## Eval Example 2 — Next.js BFF Mutation & CSRF Verification (`nextjs-frontend-engineering`)
- **Task Prompt**: *"Add a client-side helper to update member profile via `PATCH /api/v1/clubs/{clubId}/members/{memberId}`."*
- **Pass Criteria (`must_include`)**:
  - Uses `apiRequest()` in `apps/web/src/lib/api/client.ts` (same-origin `/api/v1/...`, `X-Requested-With: ClubHub-BFF`, double-submit `X-CSRF-Token`, `credentials: "same-origin"`).
  - Confirms route pattern matches `apps/web/src/lib/api/allowlist.ts`.
  - Updates `docs/api-contracts/openapi.yaml` and runs `npm run api:typegen` if contract fields change.
- **Fail Criteria (`must_not_include`)**:
  - Storing `access_token` or `refresh_token` in `localStorage` or calling Go services directly (`localhost:8082`) from browser components.

---

## Eval Example 3 — Non-Destructive PostgreSQL Migration (`database-engineering`)
- **Task Prompt**: *"Add an optional `nickname` column to `members` in `member_db` without losing production or seeded data."*
- **Pass Criteria (`must_include`)**:
  - Creates a **new** sequential migration pair (`000003_*.up.sql` and `000003_*.down.sql`) inside `services/member-service/migrations/` without touching `000001` or `000002`.
  - Preserves `sqlc` compatibility (`sqlc generate` + `go test -count=1 -race ./...`).
  - Notes compatibility with `infra/postgres/migrate-all.sh` (`golang-migrate` single-row `schema_migrations`).
- **Fail Criteria (`must_not_include`)**:
  - Editing already-applied migration `000001_init_member.up.sql`.
  - Suggesting `DROP TABLE` or destructive `TRUNCATE` in an `.up.sql` migration.
