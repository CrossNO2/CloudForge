# CloudForge × ClubHub — Engineering Conventions

This document defines mandatory project-wide conventions established in `M0`. All services and infrastructure modules must adhere to these rules unless superseded by an approved ADR.

---

## 1. Language Rules

- **Source code, code comments, migrations, documentation (`docs/`), reports (`./reports/`), and commit messages**: Always **English**.
- **Interactive discussions with the Project Owner**: Match the Project Owner's language.

---

## 2. Git Workflow & Commit Policy

### Branching Strategy
- `main`: Stable, verified, and Project-Owner-approved milestones.
- `feature/<name>`: New features or service milestones.
- `fix/<name>`: Bug fixes.
- `infra/<name>`: Infrastructure, CI/CD, and Terraform changes.

### Conventional Commits
Format: `<type>(<scope>): <imperative summary>`

Common types: `feat`, `fix`, `docs`, `chore`, `refactor`, `test`, `ci`, `perf`, `build`.

Examples:
- `chore(repo): initialize CloudForge x ClubHub foundation and M0 docs`
- `docs(design): add PRD, domain model, and service boundaries`
- `feat(identity): implement JWT access and refresh token lifecycle`
- `fix(event): prevent concurrent registration overselling`
- `test(attendance): verify duplicate check-in rejection under concurrency`

### Milestone Commit & Security Rules
- Commit only after verification passes and the Project Owner reviews and approves.
- Never commit `.env` files, real credentials, API keys, private keys, or real personal data.
- Never use destructive Git operations (`reset --hard`, `--force`, deleting branches) without explicit Project Owner approval.

---

## 3. Repository Layout Policy

- Follow incremental structure: do **not** create empty directories for future services (`services/`, `infrastructure/`, `mlops/`, `production-labs/`).
- Create each service directory (e.g., `services/identity-service/`) only when its milestone begins.
- Each Go service maintains its own `go.mod` and dependencies.

---

## 4. REST API & Error Response Convention

All services must return a consistent JSON error envelope so clients and gateway/observability tools can parse failures uniformly:

```json
{
  "error": {
    "code": "RESOURCE_CONFLICT",
    "message": "Event has reached maximum capacity.",
    "request_id": "req_01J...",
    "details": [
      {
        "field": "event_id",
        "reason": "capacity_exhausted"
      }
    ]
  }
}
```

### Standard Error Rules
- `code`: Machine-readable `UPPER_SNAKE_CASE` error identifier (e.g., `VALIDATION_ERROR`, `UNAUTHORIZED`, `FORBIDDEN`, `NOT_FOUND`, `RESOURCE_CONFLICT`, `IDEMPOTENCY_CONFLICT`, `INTERNAL_ERROR`).
- `message`: Safe, human-readable summary—never leak stack traces, SQL errors, or internal secrets.
- `request_id`: Always echo the request correlation ID from middleware/context.
- `details`: Optional array for field-level validation errors.

### HTTP Status Code Mapping
- `400 Bad Request`: Malformed JSON or invalid request syntax.
- `401 Unauthorized`: Missing, expired, or invalid authentication token.
- `403 Forbidden`: Authenticated user lacks permission or cross-club access is attempted.
- `404 Not Found`: Target resource does not exist (or is outside authorized `club_id` scope where appropriate).
- `409 Conflict`: Business uniqueness violation, state transition conflict, or capacity exhaustion.
- `422 Unprocessable Entity`: Semantically invalid business input (validation errors).
- `429 Too Many Requests`: Rate limit exceeded.
- `500 Internal Server Error`: Unexpected failure (logged internally with full context; sanitized externally).

---

## 5. Observability & Structured Logging (`slog`)

- Use Go's standard `log/slog` with JSON output in non-local environments.
- Every incoming HTTP request must receive or propagate a `request_id` (and `correlation_id` across service hops).
- Standard request log fields: `request_id`, `service`, `method`, `route`, `status`, `duration_ms`, `club_id` (when authenticated), `error` (when applicable).
- **Mandatory Redaction**: Never log passwords, password hashes, JWTs, refresh tokens, QR secrets, authorization headers, or sensitive personal data.

---

## 6. Go Engineering Standards

- Prefer the Go standard library before adding third-party dependencies.
- Handle every error explicitly (`if err != nil`); wrap errors with context (`fmt.Errorf("...: %w", err)`).
- Inject dependencies via constructors (`NewService(repo, logger, ...)`), never via global mutable state.
- Propagate `context.Context` as the first parameter in handlers, services, and repository methods.
- Write table-driven unit tests alongside implementation and verify concurrency-sensitive code with `-race`.
- Every service must expose `/healthz` (liveness) and `/readyz` (readiness, checking DB connectivity) endpoints and support graceful shutdown on `SIGINT`/`SIGTERM`.
