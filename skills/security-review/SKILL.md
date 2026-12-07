---
name: security-review
version: 1.0.0
description: Audit CloudForge Go RBAC scopes, Next.js BFF cookie/CSRF security, MCP tool boundaries, prompt injection defenses, and secret hygiene.
activation_conditions:
  - security audit or security review
  - RBAC cross-club IDOR or privilege escalation check
  - BFF CSRF, HttpOnly cookie, or path traversal audit
  - MCP tool allowlist or indirect prompt injection defense
allowed_tags: [security, rbac, csrf, mcp-security, audit, owasp]
---

## Required Context
- [Authorization Matrix](../../docs/architecture/AUTHORIZATION_MATRIX.md) and [Service Boundaries](../../docs/architecture/SERVICE_BOUNDARIES.md).
- [ADR-0004 BFF Security](../../docs/adr/0004-nextjs-bff-session-and-csrf.md), [ADR-0008 MCP Governance](../../docs/adr/0008-mcp-security-and-orchestration-governance.md), and [Security Governance](../../docs/ai/SECURITY_GOVERNANCE.md).
- [ClubHub Security Checklist](references/clubhub-security-checklist.md).

## Instructions
1. Verify backend RBAC & tenant isolation: every endpoint checks `club_id` (and `department_id` for `DEPARTMENT_LEADER`) from verified JWT claims; reject cross-club access and privilege escalation with `403`.
2. Verify Next.js BFF boundaries: session/refresh tokens stay server-side in Redis; cookies carry `HttpOnly`, `SameSite=Lax`, `Secure` (prod); all mutations enforce `Origin`/`Referer`, `X-Requested-With: ClubHub-BFF`, and double-submit `X-CSRF-Token`.
3. Audit proxy and MCP allowlists for default-deny routing, path traversal (`..`, `%2e%2e`, symlinks), `.env*`/private-key blocking, and read-only SQL enforcement (`READ ONLY` role + `statement_timeout`).
4. Verify untrusted data separation (tool outputs and repo content wrapped in `<untrusted_data>` delimiters) and secret redaction across logs, artifacts, and outbound LLM payloads.
5. Verify immutable audit trails (`audit_logs`, `attendance_change_history`) capture sensitive operations with zero sensitive tokens leaked.

## Expected Outputs
- Severity-ranked review report (`CRITICAL | HIGH | MEDIUM | LOW | PASS`) with exact file/line references, exploit paths, concrete remediations, and required negative verification tests.

## Constraints
- Never authorize write access to production ClubHub databases or external PII transmission from CLB Vẽ — HAU to LLM providers.
- Never approve disabling CSRF checks, relaxing `allowlist.ts`, exposing unrestricted shell/SQL MCP tools, or storing tokens in browser `localStorage`.

## Verification Checklist
- [ ] Negative RBAC tests (`403` cross-club, privilege escalation, department scope) verified.
- [ ] BFF live E2E security gates (`e2e/security-gates.spec.ts`) and Vitest CSRF/cookie tests pass.
- [ ] Zero secrets, DSN passwords, JWTs, or `.env` values appear in logs, fixtures, or commits.

## References
- [ClubHub Security Checklist](references/clubhub-security-checklist.md)
- [Agent Hub Security & Governance Spec](../../docs/ai/SECURITY_GOVERNANCE.md)
- [Authorization Matrix](../../docs/architecture/AUTHORIZATION_MATRIX.md)

## Examples
- See [Evaluation Tasks](evals/tasks.json) for cross-club IDOR, Next.js BFF CSRF/cookie, and MCP path-traversal/prompt-injection audit tasks.
