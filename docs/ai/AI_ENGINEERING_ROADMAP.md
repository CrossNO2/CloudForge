# CloudForge — AI Engineering Roadmap (`AI-01`–`AI-08`)

This document defines the **AI Engineering pillar** of CloudForge using the **Hybrid AI Agent Hub** strategy ([ADR-0007](../adr/0007-hybrid-ai-agent-hub-architecture.md), [ADR-0008](../adr/0008-mcp-security-and-orchestration-governance.md)).

> **Sequencing & Scope Boundary**:
> - Pre-cloud ClubHub BFF hardening (`FE2`, `FE3`) completes **before** writing AI runtime or MCP server code (`AI-01`–`AI-08`).
> - `AI-01`–`AI-08` focus on **LLM workflows, Agent Skills, MCP, and Multi-Agent Orchestration**, and remain strictly separate from **`M15`** (MLOps, MLflow, model serving, and GPU infrastructure).

---

## 1. Hybrid Agent Hub Component Architecture

```mermaid
flowchart TB
    subgraph UI["Agent Hub Web UI (apps/agent-hub - Next.js)"]
        WUI["Workflows / Approvals / Registries / Traces"]
    end

    subgraph CP["Agent Hub API & Control Plane (services/agent-hub-api - FastAPI)"]
        AR["Agent Registry"]
        SR["Skill Registry"]
        WM["Workflow Manager"]
        AM["Approval Manager (HITL)"]
        ART["Artifact & Audit Manager"]
    end

    subgraph RT["Agent Runtime & Orchestrator (Python 3.12)"]
        SM["Explicit Workflow State Machine"]
        CM["Context Assembly Manager"]
        PA["Model Provider Adapter (Gemini + Mock)"]
        TE["Policy-Checked Tool Executor"]
        MCM["MCP Client Manager"]
        subgraph AGENTS["Specialized Agents (MVP: 3-4 roles)"]
            A1["Architect Agent"]
            A2["Specialist Agent (Go / Next.js)"]
            A3["QA & Security Reviewer"]
        end
    end

    subgraph DATA["Isolated Agent Hub Persistence"]
        DB[("PostgreSQL: agent_hub_db")]
        STOR[("Artifacts: Local FS -> S3")]
        OBS["Structured Logs & OpenTelemetry"]
    end

    subgraph MCP["Controlled MCP Servers (services/mcp-servers)"]
        M1["mcp-repo-reader (Read-Only)"]
        M2["mcp-postgres-inspector (Read-Only)"]
        M3["mcp-github-readonly (Phase 2)"]
    end

    subgraph TARGET["Integration Target: CloudForge x ClubHub"]
        REPO["Git Workspace (Go + Next.js)"]
        CHDB[("ClubHub Dev DBs (Read-Only)")]
    end

    WUI --> CP
    CP --> RT
    CP --> DB
    ART --> STOR
    RT --> DB
    RT --> OBS
    SM --> AGENTS
    AGENTS --> CM
    AGENTS --> PA
    AGENTS --> TE
    TE --> MCM
    MCM --> M1
    MCM --> M2
    MCM --> M3
    M1 --> REPO
    M2 --> CHDB
```

---

## 2. AI Engineering Workstreams (`AI-01`–`AI-08`)

All workstreams (`AI-01`–`AI-08`) are implemented on `main` (via `ai-hub`), with live AWS `terraform apply` in `AI-08` gated on Project Owner AWS account and cost approval.

| ID | Workstream | Primary Deliverables | Dependencies | Status |
|---|---|---|---|---|
| `AI-01` | LLM-Assisted Software Engineering | `docs/ai/LLM_ENGINEERING_GUIDELINES.md`, prompt/context templates, verification checklist, baseline eval examples | Slice A0, `FE2`, `FE3` | `ACCEPTED` |
| `AI-02` | Agent Skills Engineering | Version-controlled `skills/` library (`go-backend-engineering`, `nextjs-frontend-engineering`, `database-engineering`, `security-review`) + schema validator & evals | `AI-01` | `ACCEPTED` |
| `AI-03` | MCP Engineering | `services/mcp-servers/` (`mcp-repo-reader`, `mcp-postgres-inspector`, later `mcp-github-readonly`) with official Python `mcp` SDK + security boundary tests | `AI-01` | `ACCEPTED` |
| `AI-04` | Multi-Agent Orchestration | 3–4 core agent roles (`Architect`, `Backend`/`Frontend`, `QA & Security Reviewer`) executing 1 real ClubHub workflow with non-overlapping file ownership | `AI-02`, `AI-03` | `ACCEPTED` |
| `AI-05` | Workflow Engineering | `services/agent-hub-api/` FastAPI runtime, `agent_hub_db` migrations, explicit state machine, checkpoints, retry/timeout/budget guardrails, HITL approval APIs, LangGraph evaluation ADR | `AI-03`, `AI-04` | `ACCEPTED` |
| `AI-06` | CloudForge Agent Hub UI MVP | `apps/agent-hub/` Next.js App Router UI (Agent Registry, Skills Registry, MCP Registry, Workflow Manager/History, Approval Center) | `AI-05` | `ACCEPTED` |
| `AI-07` | Governance & Agent Observability | Golden eval datasets, Single-Agent vs Multi-Agent benchmark report, OpenTelemetry traces, token/cost telemetry, security & redaction regression suite | `AI-05`, `AI-06` | `ACCEPTED` |
| `AI-08` | Independent Cloud Deployment | Containerized `agent-hub-api` + `apps/agent-hub` + MCP deployment on AWS ECS, S3 artifacts, Secrets Manager, IAM isolation, budget alerts | `AI-07`, `M11`, `M12` | `ACCEPTED` |

---

## 3. Incremental Delivery Order

1. **Slice A0 (Done on Docs)**: ADR-0007, ADR-0008, roadmap, technical spec, security governance, and milestone integration.
2. **Pre-requisite ClubHub Closure**: Complete `FE2` (Slice 2 — Server Components, `src/features/*`, `members/[memberId]`, VI default) and `FE3` (full OpenAPI schemas, `openapi-typescript`, Vitest, Playwright security & workflow tests).
3. **Slice A1 (`AI-01` + `AI-02`)**: Establish LLM guidelines and 4 high-value repository skills with deterministic validation/eval tasks.
4. **Slice A2 (`AI-03`)**: Implement and security-test the 2 controlled read-only MCP servers (`mcp-repo-reader`, `mcp-postgres-inspector`).
5. **Slice A3 (`AI-04` + `AI-05`)**: Build Python FastAPI Agent Hub Core (`agent_hub_db`, Google Gemini API + `MockProvider`, explicit state machine) and execute 1 verified multi-agent ClubHub workflow.
6. **Slice A4 (`AI-06`)**: Build the decoupled `apps/agent-hub/` Release 1 MVP UI.
7. **Slice A5 (`AI-07`)**: Add golden eval benchmarks, OpenTelemetry traces, and cost governance metrics.
8. **Slice A6 (`AI-08`)**: Deploy Agent Hub independently on AWS only after local workflows are stable and `M11`–`M12` cloud foundations exist.

---

## 4. Learning Plan (Balanced Engineering & Mastery)

Every module follows `UNDERSTAND -> TEACH -> DESIGN -> PROPOSE -> APPROVE -> IMPLEMENT -> VERIFY -> REVIEW -> ACCEPT -> COMMIT`:

1. **Module 1 (`AI-01`–`AI-02`) — LLM Fundamentals & Context Engineering**: Context window budgeting, structured JSON/Pydantic outputs, temperature/sampling, hallucination mitigation, modular `SKILL.md` authoring.
2. **Module 2 (`AI-03`) — MCP Protocol & AI Security**: Tools vs Resources vs Prompts, stdio vs HTTP transport, least-privilege DB roles, path confinement, and indirect prompt injection defense.
3. **Module 3 (`AI-04`–`AI-05`) — Agent Loops & Workflow State Machines**: Tool-calling loops, deterministic state transitions, idempotency keys, checkpoint/resume recovery, retry/timeout policies, and single- vs multi-agent benchmarking.
4. **Module 4 (`AI-06`–`AI-07`) — Agent Observability & Evaluation**: Eval dataset design, first-pass success rate, rework rate, token/cost attribution, OpenTelemetry span instrumentation.
5. **Module 5 (`AI-08`) — Cloud AI Operations & FinOps**: Isolated IAM boundaries, AWS Secrets Manager integration, S3 artifact lifecycles, and cloud + API cost caps.

---

## 5. Portfolio & CV Evidence Standards

Only verified, implemented artifacts may be cited in portfolio materials:
- Architecture diagrams & ADRs ([ADR-0007](../adr/0007-hybrid-ai-agent-hub-architecture.md), [ADR-0008](../adr/0008-mcp-security-and-orchestration-governance.md))
- Versioned skill specifications (`skills/`) and schema validation logs
- MCP server implementations (`services/mcp-servers/`) with automated negative security test results
- End-to-end execution traces, checkpoint recovery demos, and Single vs Multi-Agent eval reports
- AWS deployment Terraform/ECS evidence and cost measurements (`AI-08`)
