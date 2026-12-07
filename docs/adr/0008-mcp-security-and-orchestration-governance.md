# ADR-0008: MCP Security Boundaries & Multi-Agent Orchestration Governance

- **Status**: Accepted
- **Date**: 2026-12-07
- **Authors**: Project Owner (Cross), Antigravity (Orchestrator)

## Context

Allowing LLM-driven agents to inspect repositories, read database schemas, or participate in multi-agent engineering workflows creates security, data-leakage, cost, and concurrency risks—especially indirect prompt injection from external text, accidental credential disclosure, runaway token loops, and conflicting file edits across agents.

## Decision

Enforce strict security boundaries and incremental governance across MCP integrations and multi-agent orchestration:

### 1. MCP Read-Only Default & Explicit Tool Allowlists
- Start with two controlled **read-only** MCP servers in `AI-03`:
  1. `mcp-repo-reader`: Allowlisted filesystem/repository reader locked to `REPO_ROOT` (blocks path traversal and sensitive files such as `.env*`, private keys, and credentials).
  2. `mcp-postgres-inspector`: Connects to local development PostgreSQL only via a dedicated `READ ONLY` role (`default_transaction_read_only = on`, `statement_timeout = 3s`) to inspect tables, migration versions, and `EXPLAIN` plans.
- Expand to `mcp-github-readonly` only when concrete CI/PR review workflows require it.
- Enforce **default deny**: every agent may invoke only the explicit tools registered in `AgentRegistry.allowed_tools`.
- **Hard Prohibitions**: Never expose unrestricted shell execution, unrestricted SQL mutation (`INSERT`/`UPDATE`/`DELETE`/`DROP`), automatic `git push`/`merge`, or unapproved AWS/production write actions via MCP.

### 2. Untrusted Data Boundary & Secret Redaction
- Classify context strictly into trusted layers (`system_instructions`, `agent_instructions`, `skill_instructions`, `task_context`) versus **untrusted data** (`retrieved_documents`, `tool_outputs`, repository file contents, database cell values).
- Wrap all tool outputs in explicit structural delimiters and validate input arguments and output payload sizes/schemas; never treat tool outputs or repository text as executable instructions.
- Apply secret redaction middleware before external LLM provider requests (including Google Gemini API) and before persisting execution logs, workflow artifacts, or `tool_audit_logs`. Never connect AI workflows to production club PII.

### 3. Human-in-the-Loop (HITL) Approval Gates
- Require explicit Project Owner approval recorded in `Approval Manager` at:
  - `AWAITING_PLAN_APPROVAL`: before decomposing and executing an implementation plan.
  - `AWAITING_ACCEPTANCE`: before accepting generated diffs, reports, or workflow completion.
  - Any future write-capable tool invocation (separate read vs write permissions).

### 4. Bounded Multi-Agent Orchestration & Empirical Evaluation
- Start `AI-04` with **3–4 core roles** (`Architect Agent`, `Backend/Frontend Agent`, and `QA & Security Reviewer`) executing a single real ClubHub engineering workflow.
- Enforce **non-overlapping file ownership** per step: concurrent agents must never independently modify the same files.
- Enforce hard runtime guardrails on every workflow (`max_steps`, `max_retries_per_step`, `step_timeout_s`, and `max_budget_usd_per_workflow`).
- Benchmark Multi-Agent workflows against a Single-Agent baseline on task pass rate, defect detection, latency, and token cost before introducing additional specialized agents (`Database Agent`, `DevOps Agent`).

## Consequences

### Positive
- Eliminates silent code corruption, unapproved database mutations, and unauthorized `git push`/cloud deployments.
- Reduces indirect prompt-injection blast radius through read-only isolation and explicit human approval gates.
- Prevents runaway LLM API costs via per-workflow token/budget caps and `MockProvider` CI testing.

### Negative / Trade-offs
- Human approval checkpoints intentionally pause end-to-end automation and prevent zero-touch autonomous merges.
- Maintaining strict allowlists, redaction filters, and non-overlapping file assignments adds initial engineering overhead in `AI-03`–`AI-05`.
