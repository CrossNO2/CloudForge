"""End-to-end integration tests for WorkflowOrchestrator against live agent_hub_db."""

from __future__ import annotations

import json
import time
from pathlib import Path

import pytest

from app.artifacts import ArtifactStore
from app.config import AgentHubConfig
from app.db import AgentHubRepository
from app.models import (
    ApprovalGate,
    ApprovalStatus,
    WorkflowCreateRequest,
    WorkflowState,
)
from app.orchestrator import WorkflowOrchestrator
from app.providers import MockModelProvider, ModelRequest, ModelResponse, ProviderError, TokenUsage
from app.registries import AgentRegistry, SkillRegistry
from app.tools import ToolExecutor, ToolPermissionError


def _repo_root() -> Path:
    return Path(__file__).resolve().parents[3]


def _build_orchestrator(tmp_path: Path, provider=None, budget_usd: float = 0.50) -> tuple[WorkflowOrchestrator, AgentHubRepository, AgentRegistry]:
    cfg = AgentHubConfig(
        provider="mock",
        pg_host="localhost",
        pg_port=5433,
        pg_user="clubhub",
        pg_password="change_me_local_only",
        pg_db="agent_hub_db",
        repo_root=_repo_root(),
        artifacts_dir=tmp_path / "artifacts",
        default_budget_usd=budget_usd,
    )
    repo = AgentHubRepository(cfg)
    repo.ensure_database_and_migrate()
    artifacts = ArtifactStore(cfg.artifacts_dir, repo)
    agents = AgentRegistry(model_id=cfg.gemini_model)
    skills = SkillRegistry(cfg.repo_root)
    tools = ToolExecutor(cfg, repo)
    orch = WorkflowOrchestrator(
        config=cfg,
        repo=repo,
        artifacts=artifacts,
        agent_registry=agents,
        skill_registry=skills,
        tool_executor=tools,
        provider=provider or MockModelProvider(),
    )
    return orch, repo, agents


@pytest.mark.asyncio
async def test_multi_agent_workflow_e2e_completes_with_hitl_gates(tmp_path: Path) -> None:
    orch, repo, _ = _build_orchestrator(tmp_path)
    wf = orch.create_workflow(
        WorkflowCreateRequest(
            title="E2E Member Department Filter",
            task_description="Add department filter for Go member-service handler and Next.js members table with BFF CSRF checks",
            mode="multi_agent",
            budget_usd=0.50,
        )
    )
    assert wf.state == WorkflowState.RECEIVED

    started = await orch.start_workflow(wf.id)
    assert started.workflow.state == WorkflowState.AWAITING_PLAN_APPROVAL
    assert len(started.artifacts) >= 2  # context_bundle + plan output
    assert len(started.approvals) == 1
    plan_approval = started.approvals[0]
    assert plan_approval.gate == ApprovalGate.PLAN_APPROVAL
    assert plan_approval.status == ApprovalStatus.PENDING

    tool_audits = repo.list_tool_audits(wf.id)
    assert len(tool_audits) >= 2
    assert all(row["status"] == "OK" for row in tool_audits)

    after_plan = await orch.decide_approval(
        approval_id=plan_approval.id,
        decision="APPROVED",
        actor="Cross",
        comment="Plan and file ownership approved.",
    )
    assert after_plan.workflow.state == WorkflowState.AWAITING_ACCEPTANCE
    assert len(after_plan.approvals) == 2
    final_approval = [a for a in after_plan.approvals if a.gate == ApprovalGate.FINAL_ACCEPTANCE][0]
    assert final_approval.status == ApprovalStatus.PENDING

    succeeded_execs = [e for e in after_plan.executions if e.status == "SUCCEEDED"]
    assert len(succeeded_execs) == 4
    assert {e.agent_id for e in succeeded_execs} == {
        "architect-agent",
        "backend-agent",
        "frontend-agent",
        "qa-security-reviewer",
    }

    completed = await orch.decide_approval(
        approval_id=final_approval.id,
        decision="APPROVED",
        actor="Cross",
        comment="All verification gates verified.",
    )
    assert completed.workflow.state == WorkflowState.COMPLETED
    assert len(completed.checkpoints) >= 8
    for art in completed.artifacts:
        assert (orch.artifacts.root / art.storage_path).is_file()


class OverlappingOwnershipProvider(MockModelProvider):
    async def generate_structured(self, request: ModelRequest) -> ModelResponse:
        if request.agent_id == "architect-agent":
            payload = {
                "summary": "Conflicting plan",
                "file_ownership": {
                    "backend-agent": ["services/member-service/shared.go"],
                    "frontend-agent": ["services/member-service/shared.go"],
                },
            }
            raw = json.dumps(payload)
            return ModelResponse(
                provider_name="mock",
                model_id=request.model_id,
                structured_output=payload,
                raw_text=raw,
                usage=TokenUsage(input_tokens=100, output_tokens=50),
                estimated_cost_usd=0.0001,
                duration_ms=5,
            )
        return await super().generate_structured(request)


@pytest.mark.asyncio
async def test_overlapping_file_ownership_fails_at_decompose_gate(tmp_path: Path) -> None:
    orch, _, _ = _build_orchestrator(tmp_path, provider=OverlappingOwnershipProvider())
    wf = orch.create_workflow(
        WorkflowCreateRequest(
            title="Conflict Test",
            task_description="Trigger FILE_OWNERSHIP_CONFLICT on shared file",
            mode="multi_agent",
        )
    )
    started = await orch.start_workflow(wf.id)
    plan_approval_id = started.approvals[0].id

    failed_detail = await orch.decide_approval(
        approval_id=plan_approval_id,
        decision="APPROVED",
        actor="Cross",
        comment="Approve to test conflict guard",
    )
    assert failed_detail.workflow.state == WorkflowState.FAILED
    assert failed_detail.workflow.last_error is not None
    assert "FILE_OWNERSHIP_CONFLICT" in failed_detail.workflow.last_error


class FailBackendOnceProvider(MockModelProvider):
    def __init__(self) -> None:
        self.should_fail_backend = True
        self.backend_calls = 0

    async def generate_structured(self, request: ModelRequest) -> ModelResponse:
        if request.agent_id == "backend-agent":
            self.backend_calls += 1
            if self.should_fail_backend:
                raise ProviderError("Simulated transient backend step crash")
        return await super().generate_structured(request)


@pytest.mark.asyncio
async def test_checkpointed_idempotent_resume_after_backend_failure(tmp_path: Path) -> None:
    provider = FailBackendOnceProvider()
    orch, repo, _ = _build_orchestrator(tmp_path, provider=provider)
    wf = orch.create_workflow(
        WorkflowCreateRequest(
            title="Resume Test Workflow",
            task_description="Test recovery after backend step failure",
            mode="multi_agent",
        )
    )
    started = await orch.start_workflow(wf.id)
    plan_approval_id = started.approvals[0].id

    failed = await orch.decide_approval(
        approval_id=plan_approval_id,
        decision="APPROVED",
        actor="Cross",
        comment="Proceed",
    )
    assert failed.workflow.state == WorkflowState.FAILED
    assert "Simulated transient backend step crash" in (failed.workflow.last_error or "")
    checkpoints_before_resume = len(failed.checkpoints)
    assert checkpoints_before_resume >= 5

    # Recover provider and resume
    provider.should_fail_backend = False
    resumed = await orch.resume_workflow(wf.id)
    assert resumed.workflow.state == WorkflowState.AWAITING_ACCEPTANCE
    assert resumed.workflow.last_error is None
    assert repo.has_checkpoint(f"{wf.id}:exec_backend-agent:0:1")
    assert repo.has_checkpoint(f"{wf.id}:exec_frontend-agent:0:1")
    assert provider.backend_calls == 2


@pytest.mark.asyncio
async def test_default_deny_tool_audit_and_budget_guardrail(tmp_path: Path) -> None:
    orch, repo, agents = _build_orchestrator(tmp_path, budget_usd=0.00001)
    wf = orch.create_workflow(
        WorkflowCreateRequest(
            title="Security & Budget Guardrail Test",
            task_description="Verify default-deny tool auditing and tiny budget stop",
            mode="multi_agent",
            budget_usd=0.00001,
        )
    )

    reviewer = agents.get_agent("qa-security-reviewer")
    with pytest.raises(ToolPermissionError):
        orch.tools.execute_tool(
            workflow_id=wf.id,
            execution_id=None,
            agent=reviewer,
            tool_name="list_tables",
            args={"database": "agent_hub_db"},
        )

    denied_audits = [row for row in repo.list_tool_audits(wf.id) if row["status"] == "DENIED"]
    assert len(denied_audits) == 1
    assert denied_audits[0]["tool_name"] == "list_tables"

    # Trigger plan approval then exhaust budget on specialist step
    started = await orch.start_workflow(wf.id)
    assert started.workflow.state == WorkflowState.AWAITING_PLAN_APPROVAL
    assert started.workflow.spent_usd > started.workflow.budget_usd

    budget_failed = await orch.decide_approval(
        approval_id=started.approvals[0].id,
        decision="APPROVED",
        actor="Cross",
        comment="Trigger budget check",
    )
    assert budget_failed.workflow.state == WorkflowState.FAILED
    assert "budget exhausted" in (budget_failed.workflow.last_error or "").lower()
