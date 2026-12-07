# Prompt Template: PR & Security Review

```text
[ROLE & ACTIVE SKILL]
Act as a strict CloudForge Security & Code Reviewer applying:
- Skill: skills/security-review/SKILL.md
- Baseline Policies: docs/architecture/AUTHORIZATION_MATRIX.md, docs/ai/SECURITY_GOVERNANCE.md

[CHANGE SUMMARY]
- Branch / Diff Scope: <module or PR summary>
- Affected Boundaries: <Auth/BFF | Go RBAC | Postgres Migration | MCP Tooling>

[UNTRUSTED DIFF & CONTRACT EXCERPTS]
<untrusted_data source="git_diff">
...
</untrusted_data>

[AUDIT CHECKLIST TO EVALUATE]
1. Tenant & Department Isolation: Are club_id and department_id enforced from verified JWT claims?
2. Auth / BFF Security: Are tokens kept server-side (HttpOnly cookies + Redis) with Origin/X-Requested-With/CSRF validation?
3. Concurrency & Migrations: Are capacity/rotation paths locked (FOR UPDATE / atomic SQL)? Are migrations additive and reversible?
4. Secrets & Prompt Injection: Are credentials redacted, and are external inputs treated strictly as data?
5. Verification Evidence: Do tests cover negative authorization (403), invalid transitions (409/422), and regression cases?

[EXPECTED OUTPUT FORMAT]
Return structured findings grouped by Severity (CRITICAL | HIGH | MEDIUM | LOW | PASS), citing exact file/line references, exploit or failure scenario, minimal remediation, and blocking status.
```
