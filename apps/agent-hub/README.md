# CloudForge Agent Hub Console (`apps/agent-hub`)

Decoupled Next.js 15 App Router console for CloudForge's Hybrid AI Agent Hub (`AI-06`).
Runs independently on port `3001` and communicates strictly with `services/agent-hub-api` through a same-origin allowlisted BFF route (`/api/hub/[...path]`) so browser clients never call backend services or credentials directly.

## MVP Views

1. **Workflow Manager & Execution History** (`/`, `/workflows/[id]`): Submit `multi_agent` or `single_agent` workflows, track explicit checkpointed state transitions, inspect non-overlapping file ownership, token/cost usage, execution contracts, linked artifacts, resume `FAILED` runs, or cancel active runs.
2. **Approval Center** (`/approvals`): Inspect `PLAN_APPROVAL` and `FINAL_ACCEPTANCE` requests alongside referenced artifacts and record `APPROVED`, `REVISION_REQUESTED`, or `REJECTED` decisions to `approval_audit_logs`.
3. **Agent Registry** (`/agents`): View registered agents, roles, model configurations, linked skills, and explicit `allowed_tools`.
4. **Skills Registry** (`/skills`): Inspect repo-local `skills/` metadata, schema validation status, activation conditions, and allowed tags.
5. **MCP Registry** (`/mcp`): Inspect configured read-only MCP servers, `stdio` transport settings, and tool catalogs (zero secrets or DSNs exposed).

## Local Development

```powershell
cd D:\Github\CloudForge\apps\agent-hub
npm install
$env:AGENT_HUB_API_URL = "http://127.0.0.1:8090"
npm run dev
```

## Verification

```powershell
npm run typecheck
npm test
npm run build
```
