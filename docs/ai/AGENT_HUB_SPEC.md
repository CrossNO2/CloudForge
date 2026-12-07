# CloudForge Hybrid Agent Hub — Technical Specification

- **Status**: Proposed Baseline (Phase 0 / Slice A0)
- **Related ADRs**: [ADR-0007](../adr/0007-hybrid-ai-agent-hub-architecture.md), [ADR-0008](../adr/0008-mcp-security-and-orchestration-governance.md)

---

## 1. Model Provider Abstraction (`services/agent-hub-api`)

To avoid vendor lock-in while staying pragmatic in MVP, define one explicit Python `Protocol` (`ModelProvider`):

- **Capabilities**:
  - `model_id` & provider metadata
  - `generate(...)`: text & structured JSON output validated against a Pydantic v2 schema
  - `generate_with_tools(...)`: standardized tool-call requests and responses
  - `usage`: `input_tokens`, `output_tokens`, `cached_tokens` (if available), and `estimated_cost_usd`
  - `timeout_s`: per-request network deadline (default `45s`)
  - `retry_policy`: bounded exponential backoff only on transient `429` / `5xx` responses (never retry validation/auth errors blindly)
  - Normalized error hierarchy: `ProviderAuthError`, `ProviderRateLimitError`, `ProviderTimeoutError`, `ProviderSchemaError`
- **Initial Providers**:
  1. **`GeminiModelProvider`** (Google Gemini API) for live development and local workflow execution.
  2. **`MockModelProvider`** returning deterministic scripted tool calls and structured outputs for fast, zero-cost CI and regression tests.

---

## 2. Agent Execution Contract

Every individual agent invocation writes an immutable record to `agent_hub_db.agent_executions` (with sensitive strings redacted):

| Field | Type | Description |
|---|---|---|
| `execution_id` | UUID | Unique identifier for this agent run |
| `workflow_id` | UUID | Parent workflow run identifier |
| `step_id` | string | Step node name inside the workflow state machine |
| `agent_id` | string | Logical agent identifier (e.g., `architect-agent`) |
| `agent_version` | string | Version hash / semver from Agent Registry |
| `task_description` | text | Bounded prompt goal for this step |
| `input_context_refs` | JSONB (`artifact_id[]`) | Referenced context bundles / upstream artifacts |
| `selected_skills` | JSONB (`skill_ref[]`) | Skills activated for this step (`name@version`) |
| `allowed_tools` | JSONB (`string[]`) | Effective allowlist enforced by Tool Executor |
| `model_config` | JSONB | Provider, model ID, temperature, max output tokens |
| `status` | enum | `PENDING`, `RUNNING`, `WAITING_APPROVAL`, `SUCCEEDED`, `FAILED`, `CANCELLED` |
| `output_artifact_refs` | JSONB (`artifact_id[]`) | Plan, diff, or report artifact IDs |
| `token_usage` | JSONB | `{input_tokens, output_tokens, total_tokens}` |
| `estimated_cost_usd` | numeric(10,6) | Calculated run cost |
| `duration_ms` | integer | Wall-clock execution latency |
| `error_info` | JSONB (nullable) | Normalized error code and redacted summary |
| `approval_id` | UUID (nullable) | Linked HITL approval record if gated |

---

## 3. Context & Artifact Management

Context assembly distinguishes 7 priority/trust layers:
1. `system_instructions` (Platform invariant rules — trusted)
2. `agent_instructions` (Role prompt from Agent Registry — trusted)
3. `skill_instructions` (`SKILL.md` body for activated skills — trusted)
4. `task_context` (User task + scoped metadata — trusted)
5. `retrieved_documents` (ADRs, contracts, docs — **untrusted external text**)
6. `tool_outputs` (Responses from MCP tools — **untrusted data**, wrapped in delimiters)
7. `execution_artifacts` (Upstream plans/diffs — referenced by `artifact_id`)

**Reference-by-ID Rule**: Large outputs (diffs, SQL schemas, test logs) are stored in `artifacts` with a `sha256` checksum, byte size, and short summary. Downstream agents receive the `artifact_id` and summary first, fetching targeted slices only when needed.

---

## 4. Repo-Local Agent Skills Specification (`skills/`)

```text
skills/
  _schema/
    skill.schema.json
  go-backend-engineering/
    SKILL.md
    references/
    templates/
    evals/
  nextjs-frontend-engineering/
    SKILL.md
    references/
    evals/
  database-engineering/
    SKILL.md
    references/
    evals/
  security-review/
    SKILL.md
    references/
    evals/
```

Each `SKILL.md` must declare YAML frontmatter (`name`, `version`, `description`, `activation_conditions`, `allowed_tags`) and structured sections: `Required Context`, `Instructions`, `Expected Outputs`, `Constraints`, `Verification Checklist`, `References`, and `Examples`. No empty placeholder skills may be committed.

---

## 5. Workflow State Machine (`AI-05`)

```mermaid
stateDiagram-v2
    [*] --> RECEIVED
    RECEIVED --> ANALYZING: Start workflow
    ANALYZING --> PLANNING: Context gathered
    PLANNING --> AWAITING_PLAN_APPROVAL: Plan artifact persisted
    AWAITING_PLAN_APPROVAL --> DECOMPOSING: Human APPROVED
    AWAITING_PLAN_APPROVAL --> CANCELLED: Human REJECTED

    DECOMPOSING --> EXECUTING: Subtasks & file ownership locked
    EXECUTING --> TESTING: Proposal artifacts created
    TESTING --> REVIEWING: Checks executed
    REVIEWING --> AWAITING_ACCEPTANCE: Review report created

    AWAITING_ACCEPTANCE --> COMPLETED: Human ACCEPTED
    AWAITING_ACCEPTANCE --> PLANNING: Human REQUESTED_REVISION

    ANALYZING --> FAILED: Timeout / budget / error
    PLANNING --> FAILED: Timeout / budget / error
    EXECUTING --> FAILED: Max retries exhausted
    TESTING --> FAILED: Critical check failure
    REVIEWING --> FAILED: Timeout / error

    FAILED --> EXECUTING: Manual resume from checkpoint
    RECEIVED --> CANCELLED: User cancel
    ANALYZING --> CANCELLED: User cancel
    EXECUTING --> CANCELLED: User cancel

    COMPLETED --> [*]
    CANCELLED --> [*]
```

### Reliability Guardrails
- **Checkpointing**: Every state transition persists a `workflow_checkpoints` row in `agent_hub_db` so a restarted server can resume from the last completed step.
- **Idempotency**: Every step execution derives an `idempotency_key` (`{workflow_id}:{step_id}:{attempt}`) to prevent duplicate LLM calls or duplicate approval requests on retry.
- **Hard Limits**: `max_steps = 12`, `max_retries_per_step = 2`, `step_timeout_s = 90`, `max_budget_usd_per_workflow = 0.50` (configurable per environment).

---

## 6. Agent Hub MVP Scope (`AI-06` Release 1)

### Included in MVP UI (`apps/agent-hub/`) & API (`services/agent-hub-api/`)
1. **Agent Registry**: List versioned agents, roles, model config, linked skills, and explicit `allowed_tools`.
2. **Skills Registry**: List repo-local `skills/`, version, activation rules, and last schema validation status.
3. **MCP Registry**: Show configured MCP servers, health check status, and discovered read-only tool catalog (never display credentials or env values).
4. **Workflow Manager & Execution History**: Submit task, track state transitions, inspect execution records, logs, token/cost summary, and linked artifacts; retry failed checkpoints or cancel active runs.
5. **Approval Center**: Inspect pending `AWAITING_PLAN_APPROVAL` and `AWAITING_ACCEPTANCE` requests with full plan/diff artifacts; approve or reject with required comment recorded to `approval_audit_logs`.

### Deferred to Release 2 (`AI-07` / `AI-08`)
- Multi-workflow aggregate analytics charts, embedded OpenTelemetry trace waterfall viewer, Redis/SQS distributed workers, multi-project tenancy, and AWS ECS deployment.
