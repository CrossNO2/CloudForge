# Single-Agent vs Multi-Agent Structural Baseline Benchmark

- **Generated (UTC)**: `2026-12-07T04:18:49.805898+00:00`
- **Runtime**: `services/agent-hub-api` connected to local PostgreSQL (`agent_hub_db` on `localhost:5433`)
- **Model Provider**: `MockModelProvider` (deterministic zero-cost CI/structural baseline — **not** live Gemini LLM code-quality scores)

## Per-Task Measurements

| Task | Mode | Final State | Distinct Agents | Executions | Checkpoints | Artifacts | Total Tokens | Simulated Cost (USD) | Wall Time (ms) | Disjoint Ownership Gate | Dedicated QA/Sec Agent |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---|---|
| Member Department Filter | `single_agent` | `COMPLETED` | 1 | 3 | 9 | 5 | 4980 | `$0.001434` | 1690.23 | NO (single scope) | NO |
| Member Department Filter | `multi_agent` | `COMPLETED` | 4 | 4 | 11 | 6 | 3810 | `$0.001103` | 1972.0 | YES | YES |
| Event Export & RBAC Scope | `single_agent` | `COMPLETED` | 1 | 3 | 9 | 5 | 4980 | `$0.001434` | 1683.38 | NO (single scope) | NO |
| Event Export & RBAC Scope | `multi_agent` | `COMPLETED` | 4 | 4 | 11 | 6 | 3810 | `$0.001103` | 1928.82 | YES | YES |
| Audit Log Viewer Slice | `single_agent` | `COMPLETED` | 1 | 3 | 9 | 5 | 4980 | `$0.001434` | 1690.89 | NO (single scope) | NO |
| Audit Log Viewer Slice | `multi_agent` | `COMPLETED` | 4 | 4 | 11 | 6 | 3810 | `$0.001103` | 1841.22 | YES | YES |

## Summary Comparison (Observed Baseline)

- **Single-Agent Average**: `4980.0` simulated tokens, `1688.17 ms` orchestration/DB wall time, `1` distinct generalist agent, no specialist conflict split.
- **Multi-Agent Average**: `3810.0` simulated tokens, `1914.01 ms` orchestration/DB wall time, `4` distinct role-scoped agents (`architect-agent`, `backend-agent`, `frontend-agent`, `qa-security-reviewer`) with enforced disjoint `file_ownership` + dedicated security review gate.
- **Interpretation**: Under `MockModelProvider`, focused role-scoped prompts used `0.77x` the simulated tokens of the repeated full-context generalist pass (`3810` vs `4980`), while adding more persisted checkpoints (`11` vs `9`), enforcing non-overlapping `file_ownership`, and inserting a dedicated security review gate.

## Reproducibility

```powershell
cd D:\Github\CloudForge\services\agent-hub-api
.\.venv\Scripts\python.exe tests\benchmark_single_vs_multi.py
```
