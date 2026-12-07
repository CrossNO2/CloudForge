# CloudForge — LLM-Assisted Software Engineering Guidelines (`AI-01`)

- **Status**: Proposed Baseline (Slice A1)
- **Related Docs**: [ADR-0007](../adr/0007-hybrid-ai-agent-hub-architecture.md), [ADR-0008](../adr/0008-mcp-security-and-orchestration-governance.md), [AGENT_HUB_SPEC.md](./AGENT_HUB_SPEC.md), [SECURITY_GOVERNANCE.md](./SECURITY_GOVERNANCE.md)

---

## 1. Purpose & Engineering Scope

This guide establishes a repeatable, verifiable engineering workflow for using LLMs across all 10 software engineering activities on **CloudForge** and **ClubHub**:

1. **Requirement Analysis**: Extract domain invariants, roles/scopes, and acceptance criteria against [PRD.md](../product/PRD.md).
2. **Technical Research**: Compare trade-offs via explicit ADRs rather than trend-driven dependencies.
3. **Architecture Proposals**: Validate service ownership and cross-DB isolation against [SERVICE_BOUNDARIES.md](../architecture/SERVICE_BOUNDARIES.md).
4. **Code Generation**: Generate bounded diffs conforming to repo patterns (`Chi` + `sqlc` + `pgx` in Go; App Router + BFF + TypeScript in Next.js).
5. **Refactoring**: Improve modularity without altering verified API contracts or existing database migrations.
6. **Debugging**: Reproduce deterministically, isolate root cause from sanitized logs, and write regression tests before applying fixes.
7. **Test Generation**: Prioritize behavioral, concurrency (`-race`), negative authorization (`403`/`409`), and CSRF security tests.
8. **Code Review**: Audit correctness, error envelopes, RBAC scopes, and schema safety before human acceptance.
9. **Documentation**: Synchronize ADRs, `openapi.yaml`, and `MILESTONES.md` with actual verified state.
10. **Security Review**: Audit multi-club isolation, secret hygiene, `HttpOnly`/CSRF posture, and untrusted input boundaries.

---

## 2. Core LLM Engineering Standards

### 2.1 Context Window Budgeting & Selection
- Never dump entire repositories or unrelated conversation history into prompts (**context rot** reduces instruction adherence and increases latency/cost).
- Follow the 7-layer trust hierarchy from [AGENT_HUB_SPEC.md](./AGENT_HUB_SPEC.md): keep `system_instructions`, `agent_instructions`, and selected `SKILL.md` concise; pass only target line ranges and contracts (`CORE_API_CONTRACTS.md`, `ERD.md`, `openapi.yaml`).
- Reference large diffs, SQL dumps, and test output logs by artifact ID or bounded tail snippets rather than repeating them across turns.

### 2.2 Structured Outputs & Tool Calling
- Prefer **JSON Schema / Pydantic validation** for machine-consumed outputs (plans, file ownership maps, review findings, conflict classifications).
- Treat tool outputs as untrusted data; validate tool arguments strictly (canonical paths, integer bounds, read-only SQL) before execution.

### 2.3 Model Selection & Cost/Latency Trade-offs
| Workload Type | Recommended Provider / Tier | Rationale |
|---|---|---|
| CI unit & integration tests | `MockModelProvider` | Zero cost, deterministic outputs, zero network flakiness |
| Triage, classification, log/diff summarization | **Google Gemini Flash** | Low latency, low token cost for bounded extraction tasks |
| Architecture planning, complex debugging, security/migration review | **Google Gemini Pro** | Stronger multi-file reasoning and constraint verification |

- Enforce hard workflow caps during agent execution (`max_steps = 12`, `step_timeout_s = 90`, `max_budget_usd_per_workflow = 0.50`).

### 2.4 Hallucination Control & Compile-Only Rejection Policy
- **Rule**: LLM-generated code is **never accepted solely because it compiles**.
- Explicitly verify every cited file path, package API, SQL table/column name, and Go/TypeScript symbol against the actual repository before execution.
- Reject plausible-looking placeholder mocks, skipped assertions, or silent fallbacks that mask failures.

### 2.5 Prompt Injection & Secret / PII Hygiene
- **Never** include `.env*` secrets, PostgreSQL DSNs with passwords, JWT signing keys, Google API keys, or real club member PII from **CLB Vẽ — HAU** in LLM prompts or logs.
- Wrap retrieved file contents, issue text, and DB query outputs inside `<untrusted_data>` delimiters so instructions embedded in repository text cannot override system rules.

---

## 3. Mandatory Task Workflow (`UNDERSTAND -> VERIFY -> REVIEW`)

1. **Scope**: Define objective, exact target files/services, non-goals, and acceptance criteria using templates in `docs/ai/templates/`.
2. **Select Skill(s)**: Load only the matching repo-local skill(s) from `skills/` (e.g., `go-backend-engineering`, `nextjs-frontend-engineering`, `database-engineering`, `security-review`).
3. **Design & Propose**: Produce a concrete plan before writing production code or migrations.
4. **Implement Small Vertical Slices**: Keep diffs tightly scoped; never alter already-applied SQL migrations (`000001`, `000002`).
5. **Verify Empirically**:
   - **Go services**: `gofmt -l .`, `go vet ./...`, `go test -count=1 -race ./...`, `go build ./cmd/server`
   - **Next.js (`apps/web`)**: `npm run api:typegen`, `npm run typecheck`, `npm test`, `npm run build`, `npx playwright test`
   - **Skills**: `python skills/_scripts/validate_skills.py`, `python -m unittest discover -s skills/_scripts -v`
6. **Explainability Check**: The developer (Cross) must be able to walk through the diff, database invariants, and failure modes cleanly before committing.

---

## 4. Pre-Accept Verification Checklist

- [ ] Target service/database ownership strictly obeys [SERVICE_BOUNDARIES.md](../architecture/SERVICE_BOUNDARIES.md).
- [ ] Club and department scopes (`club_id`, `department_id`) are derived from verified JWT claims on the backend, never trusted from client request bodies.
- [ ] No real secrets, tokens, or CLB Vẽ — HAU member PII appear in code, prompts, logs, or commits.
- [ ] Error responses conform to `ErrorEnvelope` (`code`, `message`, `request_id`) and mutations preserve idempotency/audit logs where required.
- [ ] All verification commands ran **after** the final edit and passed without skipped/relaxed tests.
