# CloudForge Security Review Checklist

## 1. Go Backend Authorization & Audit
- [ ] `club_id` and `department_id` derived exclusively from verified JWT claims.
- [ ] `DEPARTMENT_LEADER` restricted to assigned `department_id` on members, events, attendance, and dashboard.
- [ ] `GET /audit-logs` and account provisioning blocked (`403`) for `DEPARTMENT_LEADER` and `BOARD_MEMBER`.
- [ ] Attendance override requires mandatory `reason`, restricted to club-wide admins, and logs to `attendance_change_history` + `audit_logs`.

## 2. Next.js BFF Security (`apps/web`)
- [ ] Zero JWTs or refresh tokens in `window.localStorage` / `sessionStorage` / client responses.
- [ ] `clubhub_sid` cookie sets `HttpOnly: true`, `SameSite: "lax"`, and `__Host-` + `Secure` when `COOKIE_SECURE=true`.
- [ ] Mutations validate `Origin`/`Referer`, `X-Requested-With: ClubHub-BFF`, and double-submit `X-CSRF-Token`.
- [ ] `allowlist.ts` rejects `/api/v1/auth/*`, `..`, `%2e%2e`, backslashes, and unlisted methods.

## 3. Hybrid Agent Hub & MCP Security (`AI-03`–`AI-08`)
- [ ] MCP servers default to **Read-Only**; no shell execution or SQL mutation exposed.
- [ ] `mcp-repo-reader` blocks path traversal, symlinks outside `REPO_ROOT`, `.env*`, and key files.
- [ ] `mcp-postgres-inspector` connects with a `READ ONLY` Postgres user (`statement_timeout <= 3s`).
- [ ] Untrusted tool outputs cannot trigger writes without explicit HITL approval.
- [ ] Outbound LLM payloads and persisted logs run through secret redaction.
