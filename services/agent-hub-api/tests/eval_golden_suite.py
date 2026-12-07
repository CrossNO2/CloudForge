"""Run the AI-07 Golden Evaluation Suite against AgentHubRepository & WorkflowTracer."""

from __future__ import annotations

import asyncio
import json
import tempfile
import time
from datetime import datetime, timezone
from pathlib import Path

from app.artifacts import ArtifactStore
from app.config import AgentHubConfig
from app.db import AgentHubRepository
from app.models import ApprovalGate, WorkflowCreateRequest
from app.orchestrator import WorkflowOrchestrator
from app.providers import MockModelProvider
from app.registries import AgentRegistry, SkillRegistry
from app.security import validate_non_overlapping_ownership
from app.telemetry import WorkflowTracer
from app.tools import ToolExecutor


async def run_golden_eval() -> list[dict[str, object]]:
    repo_root = Path(__file__).resolve().parents[3]
    dataset_path = repo_root / "docs" / "ai" / "evals" / "golden-tasks.json"
    dataset = json.loads(dataset_path.read_text(encoding="utf-8"))

    results: list[dict[str, object]] = []
    with tempfile.TemporaryDirectory() as tmp:
        cfg = AgentHubConfig(
            provider="mock",
            pg_host="localhost",
            pg_port=5433,
            pg_user="clubhub",
            pg_password="change_me_local_only",
            pg_db="agent_hub_db",
            repo_root=repo_root,
            artifacts_dir=Path(tmp) / "artifacts",
        )
        repo = AgentHubRepository(cfg)
        repo.ensure_database_and_migrate()
        tracer = WorkflowTracer("cloudforge-golden-eval")
        orch = WorkflowOrchestrator(
            config=cfg,
            repo=repo,
            artifacts=ArtifactStore(cfg.artifacts_dir, repo),
            agent_registry=AgentRegistry(model_id=cfg.gemini_model),
            skill_registry=SkillRegistry(cfg.repo_root),
            tool_executor=ToolExecutor(cfg, repo),
            provider=MockModelProvider(),
            tracer=tracer,
        )

        for item in dataset["tasks"]:
            t0 = time.perf_counter()
            wf = orch.create_workflow(
                WorkflowCreateRequest(
                    title=f"Golden [{item['id']}] {item['title']}",
                    task_description=item["task_description"],
                    mode=item["mode"],
                    budget_usd=0.50,
                )
            )
            started = await orch.start_workflow(wf.id)
            plan_app = [a for a in started.approvals if a.gate == ApprovalGate.PLAN_APPROVAL][0]
            after_plan = await orch.decide_approval(
                approval_id=plan_app.id,
                decision="APPROVED",
                actor="GoldenEvalRunner",
                comment="Automated golden plan sign-off",
            )
            final_app = [a for a in after_plan.approvals if a.gate == ApprovalGate.FINAL_ACCEPTANCE][0]
            done = await orch.decide_approval(
                approval_id=final_app.id,
                decision="APPROVED",
                actor="GoldenEvalRunner",
                comment="Automated golden final sign-off",
            )

            elapsed_ms = round((time.perf_counter() - t0) * 1000.0, 2)
            skill_hit = bool(set(done.workflow.selected_skills) & set(item["expected_skill_any"]))
            conflicts = validate_non_overlapping_ownership(done.workflow.file_ownership)
            disjoint_ok = (len(conflicts) == 0) and (
                not item["require_disjoint_ownership"] or len(done.workflow.file_ownership) > 1
            )
            state_ok = done.workflow.state.value == item["expected_final_state"]
            otel_spans = tracer.get_spans_for_workflow(wf.id)
            total_tokens = sum(e.token_usage.get("total_tokens", 0) for e in done.executions)

            results.append(
                {
                    "id": item["id"],
                    "mode": item["mode"],
                    "state": done.workflow.state.value,
                    "state_ok": state_ok,
                    "skill_hit": skill_hit,
                    "disjoint_ok": disjoint_ok,
                    "otel_spans": len(otel_spans),
                    "tokens": total_tokens,
                    "cost_usd": round(done.workflow.spent_usd, 6),
                    "wall_ms": elapsed_ms,
                    "passed": state_ok and skill_hit and disjoint_ok and len(otel_spans) > 0,
                }
            )

    return results


def write_report(results: list[dict[str, object]]) -> Path:
    repo_root = Path(__file__).resolve().parents[3]
    out_path = repo_root / "docs" / "ai" / "evals" / "golden-eval-report.md"
    passed_count = sum(1 for r in results if r["passed"])

    lines = [
        "# AI-07 Golden Evaluation Dataset Report",
        "",
        f"- **Generated (UTC)**: `{datetime.now(timezone.utc).isoformat()}`",
        "- **Dataset**: `docs/ai/evals/golden-tasks.json`",
        "- **Provider**: `MockModelProvider` (deterministic structural + routing + OTel span verification)",
        f"- **Pass Rate**: `{passed_count}/{len(results)}` (`{round((passed_count / len(results)) * 100, 1)}%`)",
        "",
        "| Case ID | Mode | State | Skill Recall | Disjoint Ownership | OTel Spans | Tokens | Cost (USD) | Wall (ms) | Result |",
        "|---|---|---|---:|---:|---:|---:|---:|---:|---|",
    ]
    for r in results:
        lines.append(
            f"| `{r['id']}` | `{r['mode']}` | `{r['state']}` | "
            f"{'PASS' if r['skill_hit'] else 'FAIL'} | {'PASS' if r['disjoint_ok'] else 'FAIL'} | "
            f"{r['otel_spans']} | {r['tokens']} | `${r['cost_usd']:.6f}` | {r['wall_ms']} | "
            f"**{'PASS' if r['passed'] else 'FAIL'}** |"
        )

    lines.append("")
    out_path.write_text("\n".join(lines), encoding="utf-8")
    return out_path


if __name__ == "__main__":
    rows = asyncio.run(run_golden_eval())
    report = write_report(rows)
    print(f"Wrote golden eval report to {report} ({sum(1 for r in rows if r['passed'])}/{len(rows)} passed)")
