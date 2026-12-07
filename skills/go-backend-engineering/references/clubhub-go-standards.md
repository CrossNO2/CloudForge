# CloudForge Go Backend Engineering Standards

## 1. Service & Stack Layout
- **Services**: `identity-service` (`8081`), `member-service` (`8082`), `organization-service` (`8083`), `event-service` (`8084`), `attendance-service` (`8085`), `dashboard-service` (`8086`).
- **Libraries**: `go-chi/chi/v5`, `jackc/pgx/v5/pgxpool`, `sqlc`, `golang-migrate`, `go-playground/validator/v10`, standard library `log/slog`.

## 2. Authorization & Multi-Club Invariants
- Validate HS256 JWT on every protected route; attach normalized claims (`AccountID`, `Bindings[]`) to `context.Context`.
- Verify `club_id` URL param matches an authorized binding for the actor (unless `SUPER_ADMIN` global scope explicitly applies).
- When `DEPARTMENT_LEADER` accesses members/events/attendance/dashboard, filter strictly by bound `department_id`.
- Organizational `Position` never grants system `Role` permissions.

## 3. Standard Error Envelope & Observability
Every `4xx`/`5xx` JSON error must follow:
```json
{
  "error": {
    "code": "FORBIDDEN",
    "message": "Human-readable redacted explanation",
    "request_id": "uuid"
  }
}
```
Include `X-Request-ID` propagation and redact tokens/passwords in `slog` fields.

## 4. Database, Concurrency & Idempotency
- Use `SELECT ... FOR UPDATE` when rotating refresh tokens (`identity-service`) or updating bounded seats (`event-service` checks `registered_count < capacity AND status = 'PUBLISHED'`).
- Store `audit_logs` locally in each service DB; never issue cross-DB writes.
- Use `Idempotency-Key` + request payload SHA-256 hash so replayed requests return cached responses and mismatched payloads return `409 IDEMPOTENCY_CONFLICT`.
