# AI-07 Golden Evaluation Dataset Report

- **Generated (UTC)**: `2026-12-07T07:20:41.461278+00:00`
- **Dataset**: `docs/ai/evals/golden-tasks.json`
- **Provider**: `MockModelProvider` (deterministic structural + routing + OTel span verification)
- **Pass Rate**: `5/5` (`100.0%`)

| Case ID | Mode | State | Skill Recall | Disjoint Ownership | OTel Spans | Tokens | Cost (USD) | Wall (ms) | Result |
|---|---|---|---:|---:|---:|---:|---:|---:|---|
| `golden-01-member-filter` | `multi_agent` | `COMPLETED` | PASS | PASS | 4 | 3810 | `$0.001103` | 2033.04 | **PASS** |
| `golden-02-event-attendance-export` | `multi_agent` | `COMPLETED` | PASS | PASS | 4 | 3810 | `$0.001103` | 2306.14 | **PASS** |
| `golden-03-db-migration-index` | `multi_agent` | `COMPLETED` | PASS | PASS | 4 | 3810 | `$0.001103` | 1971.93 | **PASS** |
| `golden-04-rbac-csrf-audit` | `multi_agent` | `COMPLETED` | PASS | PASS | 4 | 3810 | `$0.001103` | 1978.5 | **PASS** |
| `golden-05-single-agent-baseline` | `single_agent` | `COMPLETED` | PASS | PASS | 3 | 4980 | `$0.001434` | 1641.92 | **PASS** |
