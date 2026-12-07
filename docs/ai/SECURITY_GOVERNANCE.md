# CloudForge Hybrid Agent Hub — Security & Governance Specification

- **Status**: Proposed Baseline (Phase 0 / Slice A0)
- **Related ADRs**: [ADR-0007](../adr/0007-hybrid-ai-agent-hub-architecture.md), [ADR-0008](../adr/0008-mcp-security-and-orchestration-governance.md)

---

## 1. Core Security Principles

1. **Proposal ≠ Execution**: An agent's capability to propose a code change, migration, or infrastructure action never grants permission to apply it directly to production, protected branches, or ClubHub databases.
2. **Least Privilege & Read-Only Default**: MCP servers and database credentials default to strictly read-only scopes.
3. **Zero ClubHub Production Exposure**: Development and test workflows operate exclusively on synthetic/seeded data; real member PII from CLB Vẽ — HAU must never be sent to external LLM APIs.
4. **Complete Attribution**: Every workflow action, MCP tool call, and human approval decision is persisted in immutable audit records.

---

## 2. MCP Server Permission Matrix

| MCP Server | Status Target | Transport | Allowed Operations | Blocked / Denied Operations |
|---|---|---|---|---|
| `mcp-repo-reader` | `AI-03` (MVP) | `stdio` (local) / scoped HTTP | `list_files`, `read_file_range` (line-bounded), `search_code`, `git_status_diff` within `REPO_ROOT` | Path traversal (`..`), symlinks escaping `REPO_ROOT`, `.env*`, `*.pem`, `*.key`, credentials, any filesystem write or shell execution |
| `mcp-postgres-inspector` | `AI-03` (MVP) | `stdio` (local) / scoped HTTP | `list_tables`, `describe_table`, `get_migration_versions`, `explain_select_query` via `READ ONLY` role + 3s `statement_timeout` | `INSERT`, `UPDATE`, `DELETE`, `DDL`, cross-host connections, production RDS access, multi-statement injection |
| `mcp-github-readonly` | `AI-03` Phase 2 | Authenticated HTTPS | `get_issue`, `get_pr_diff`, `list_ci_runs` scoped to configured repo | Force push, merge, branch deletion, org admin, repo secrets |

---

## 3. Indirect Prompt Injection & Secret Redaction Controls

- **Untrusted Input Framing**: Tool outputs and repository file contents are passed to LLM prompts inside explicit tagged data blocks (`<untrusted_tool_output tool="..." sha256="...">...</untrusted_tool_output>`) with system instructions prohibiting instruction execution from data blocks.
- **Argument & Payload Validation**: All MCP tool inputs are validated via Pydantic schemas (canonical path verification, integer bounds on line limits, single-statement `SELECT`/`EXPLAIN` AST/prefix enforcement). Tool outputs exceeding configured byte caps are truncated and spilled to referenced artifacts.
- **Secret Redaction Pipeline**: Both outbound LLM context builders and inbound logging/persistence layers scan and mask patterns matching JWTs, Bearer headers, PostgreSQL DSNs (`postgres://user:pass@`), AWS keys (`AKIA...`), and `GEMINI_API_KEY` / `OPENAI_API_KEY`.

---

## 4. Human-in-the-Loop (HITL) Governance Matrix

Explicit Project Owner approval is mandatory before executing or accepting:

| Operation Category | Required Approver | Audit Record Target |
|---|---|---|
| Architecture changes or new ADRs | Project Owner | Git PR / Approval Center |
| New major framework/runtime dependencies (e.g., LangGraph, Redis queue) | Project Owner | ADR + Approval Center |
| Authentication, RBAC, CSRF, or security policy changes | Project Owner | `approval_audit_logs` |
| Database schema migrations | Project Owner | `approval_audit_logs` |
| Destructive file/data deletions or `git push`/`merge` | Project Owner | Explicit CLI / UI confirmation |
| Any AWS resource provisioning with material cost (`M11`+, `AI-08`) | Project Owner | Terraform plan + Budget sign-off |
| Production deployment or production telemetry access | Project Owner | Change record + Approval Center |
| Any future write-capable MCP tool | Project Owner | `approval_audit_logs` + `tool_audit_logs` |

---

## 5. Required Security Verification Suite (`AI-03` & `AI-07`)

Before accepting `AI-03` or `AI-05`, automated tests must verify:
1. Path traversal attempts (`../../.env`, absolute external paths) are rejected by `mcp-repo-reader`.
2. Reading `.env`, `.env.local`, and private key extensions is blocked.
3. SQL mutation statements (`INSERT`, `UPDATE`, `DELETE`, `DROP`, `; SELECT ...`) fail at both validator and Postgres `READ ONLY` role layers in `mcp-postgres-inspector`.
4. Unauthorized tool calls outside an agent's `AgentRegistry.allowed_tools` are denied and logged in `tool_audit_logs`.
5. Secret patterns injected into synthetic inputs are redacted prior to provider invocation and prior to saving `agent_executions` or logs.
6. Exceeding `step_timeout_s` or `max_budget_usd_per_workflow` transitions the workflow cleanly to `FAILED` without infinite loops.
