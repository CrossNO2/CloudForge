# ADR-0007: Hybrid AI Agent Hub Architecture & Platform Boundaries

- **Status**: Accepted
- **Date**: 2026-12-07
- **Authors**: Project Owner (Cross), Antigravity (Orchestrator)

## Context

CloudForge integrates three engineering pillars: Cloud Infrastructure Engineering (Pillar A), ClubHub Software Engineering (Pillar B), and AI Engineering (Pillar C). As ClubHub progresses toward pre-cloud BFF hardening (`FE2`, `FE3`) and AWS deployment (`M11`–`M14`), the AI Engineering track (`AI-01`–`AI-08`) requires an architectural blueprint that:
1. Delivers real engineering assistance on CloudForge and ClubHub rather than remaining a disconnected demo.
2. Preserves a reusable, domain-agnostic Agent Platform Core so future projects can adopt the hub without inheriting ClubHub's club-management domain.
3. Never duplicates or replaces ClubHub's Go backend logic, Next.js BFF (`apps/web`), or PostgreSQL domain databases.
4. Remains cleanly distinct from `M15` (MLOps / model serving / MLflow / GPU fundamentals).

## Decision

Adopt the **Hybrid AI Agent Hub** architecture across two decoupled layers and bounded repository modules (introduced incrementally in `AI-01`–`AI-08` after `FE2` and `FE3` complete):

### 1. Two-Layer Hybrid Design
- **Reusable Agent Platform Core**: Agent Registry, Skill Registry, Model Provider Adapter, MCP Client Manager, Context & Artifact Manager, Explicit Workflow State Machine, Approval Manager, Observability, and Evaluation Runner. Contains zero ClubHub-specific business rules.
- **CloudForge Integration Layer**: Repo-local skills (`skills/`), controlled read-only MCP servers targeting the CloudForge repository and development databases, and ClubHub-oriented engineering workflows.

### 2. Planned Repository Layout & Independent UI Boundary
- `services/agent-hub-api/`: Python 3.12 + FastAPI + Pydantic v2 control plane and agent runtime.
- `services/mcp-servers/`: Controlled MCP servers implemented with the official Python `mcp` SDK (`repo-reader`, `postgres-inspector`, and later `github-readonly`).
- `apps/agent-hub/`: Independent Next.js App Router + TypeScript + Tailwind CSS + `shadcn/ui` web UI, completely decoupled from ClubHub's administrative frontend ([apps/web](../../apps/web)). ClubHub stays dedicated exclusively to club board members and department leaders.
- `skills/`: Version-controlled, repository-local Agent Skills library (`SKILL.md`, references, templates, and evaluation tasks).

### 3. Isolated Persistence & Artifacts
- Provision a dedicated logical PostgreSQL database `agent_hub_db` for agent registries, workflow state, checkpoints, execution contracts, approvals, and audit logs.
- Grant zero write permissions from Agent Hub components to ClubHub's 5 service databases (`identity_db`, `member_db`, `organization_db`, `event_db`, `attendance_db`).
- Store execution artifacts on the local filesystem during local development and transition to Amazon S3 in `AI-08`.

### 4. Vendor-Neutral Model Provider Adapter
- Define a unified Python `ModelProvider` interface supporting model identification, tool calling, Pydantic structured outputs, token/cost accounting, timeouts, bounded retries, and normalized error handling.
- Configure **Google Gemini API** as the initial real LLM provider alongside a deterministic `MockProvider` for zero-cost automated unit/integration testing in CI.

### 5. Incremental Workflow Engine & Background Execution
- Begin `AI-04`/`AI-05` with an explicit, lightweight Python workflow state machine persisted to PostgreSQL checkpoints (~250–400 lines) rather than adopting a complex orchestration framework prematurely.
- Formally evaluate LangGraph against actual branching/durability needs in a dedicated future ADR before adding it as a dependency.
- Begin with FastAPI background tasks / `asyncio` workers backed by PostgreSQL checkpoints; introduce Redis or Amazon SQS queues only when concurrency, durability, or scale justifies them.

### 6. Delivery Sequencing
- **Slice A0**: Lock down architecture, ADRs, roadmap, and specifications (this milestone).
- **Next**: Complete `FE2` (Slice 2) and `FE3` for ClubHub before writing any Agent Hub runtime or MCP server code (`AI-01`–`AI-08`).
- Keep `AI-01`–`AI-08` (agent orchestration) separated from `M15` (MLOps / model training & serving).

## Consequences

### Positive
- Prevents ClubHub's Go microservices and `apps/web` admin portal from absorbing AI orchestration complexity or leaking operational risk.
- Allows CloudForge Agent Hub to be deployed, scaled, secured, and portfolio-demonstrated independently (`AI-08`).
- Starting with **Google Gemini API** + `MockProvider` keeps automated test suites fast and free while enabling real workflow validation.
- Writing a minimal explicit state machine first ensures full engineering comprehension, transparent debugging, and interview-ready mastery before framework adoption.

### Negative / Trade-offs
- Operating a second Next.js application (`apps/agent-hub`) and Python FastAPI service (`services/agent-hub-api`) introduces separate build, dependency, and deployment pipelines compared to embedding tabs inside `apps/web`.
- Hand-rolled state machine orchestration requires careful idempotency, checkpointing, and retry discipline until or unless a framework such as LangGraph is later adopted.
