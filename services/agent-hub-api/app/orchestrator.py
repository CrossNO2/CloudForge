"""Explicit checkpointed workflow state machine & multi-agent orchestrator."""

from __future__ import annotations

import json
import uuid
from datetime import datetime, timezone
from typing import Any

from .artifacts import ArtifactStore
from .config import AgentHubConfig
from .db import AgentHubRepository
from .models import (
    ApprovalGate,
    ApprovalStatus,
    ExecutionContractView,
    WorkflowCreateRequest,
    WorkflowDetailResponse,
    WorkflowState,
    WorkflowSummary,
)
from .providers import ModelProvider, ModelRequest, ProviderError
from .registries import AgentRegistry, SkillRegistry
from .security import validate_non_overlapping_ownership
from .telemetry import WorkflowTracer
from .tools import ToolExecutor

VALID_TRANSITIONS: dict[WorkflowState, set[WorkflowState]] = {
    WorkflowState.RECEIVED: {WorkflowState.ANALYZING, WorkflowState.CANCELLED, WorkflowState.FAILED},
    WorkflowState.ANALYZING: {WorkflowState.PLANNING, WorkflowState.FAILED, WorkflowState.CANCELLED},
    WorkflowState.PLANNING: {WorkflowState.AWAITING_PLAN_APPROVAL, WorkflowState.FAILED, WorkflowState.CANCELLED},
    WorkflowState.AWAITING_PLAN_APPROVAL: {WorkflowState.DECOMPOSING, WorkflowState.CANCELLED, WorkflowState.FAILED},
    WorkflowState.DECOMPOSING: {WorkflowState.EXECUTING, WorkflowState.FAILED, WorkflowState.CANCELLED},
    WorkflowState.EXECUTING: {WorkflowState.TESTING, WorkflowState.FAILED, WorkflowState.CANCELLED},
    WorkflowState.TESTING: {WorkflowState.REVIEWING, WorkflowState.FAILED, WorkflowState.CANCELLED},
    WorkflowState.REVIEWING: {WorkflowState.AWAITING_ACCEPTANCE, WorkflowState.FAILED, WorkflowState.CANCELLED},
    WorkflowState.AWAITING_ACCEPTANCE: {WorkflowState.COMPLETED, WorkflowState.PLANNING, WorkflowState.CANCELLED, WorkflowState.FAILED},
    WorkflowState.FAILED: {WorkflowState.DECOMPOSING, WorkflowState.EXECUTING, WorkflowState.PLANNING, WorkflowState.CANCELLED},
    WorkflowState.COMPLETED: set(),
    WorkflowState.CANCELLED: set(),
}


class WorkflowError(ValueError):
    """Raised on invalid state transitions, guardrails, or missing resources."""


class WorkflowOrchestrator:
    """Explicit state machine managing multi-agent / single-agent ClubHub engineering workflows."""

    def __init__(
        self,
        *,
        config: AgentHubConfig,
        repo: AgentHubRepository,
        artifacts: ArtifactStore,
        agent_registry: AgentRegistry,
        skill_registry: SkillRegistry,
        tool_executor: ToolExecutor,
        provider: ModelProvider,
        tracer: WorkflowTracer | None = None,
    ) -> None:
        self.config = config
        self.repo = repo
        self.artifacts = artifacts
        self.agents = agent_registry
        self.skills = skill_registry
        self.tools = tool_executor
        self.provider = provider
        self.tracer = tracer or WorkflowTracer()

    def _transition(
        self,
        wf: WorkflowSummary,
        target: WorkflowState,
        *,
        step_name: str,
        attempt: int = 1,
        payload: dict[str, Any] | None = None,
        last_error: str | None = "__KEEP__",
        selected_skills: list[str] | None = None,
        file_ownership: dict[str, list[str]] | None = None,
    ) -> WorkflowSummary:
        if target not in VALID_TRANSITIONS[wf.state]:
            raise WorkflowError(f"Invalid workflow transition: {wf.state.value} -> {target.value}")
        if wf.step_count + 1 > self.config.max_steps and target not in (WorkflowState.FAILED, WorkflowState.CANCELLED):
            raise WorkflowError(f"Workflow exceeded max_steps ({self.config.max_steps}).")

        idemp_key = f"{wf.id}:{step_name}:{wf.revision_count}:{attempt}"
        self.repo.save_checkpoint(
            workflow_id=wf.id,
            idempotency_key=idemp_key,
            from_state=wf.state.value,
            to_state=target.value,
            step_name=step_name,
            payload=payload,
        )
        return self.repo.update_workflow(
            wf.id,
            state=target,
            step_delta=1,
            last_error=last_error,
            selected_skills=selected_skills,
            file_ownership=file_ownership,
        )

    async def _invoke_agent(
        self,
        *,
        wf: WorkflowSummary,
        step_id: str,
        agent_id: str,
        task_description: str,
        input_refs: list[str],
        user_prompt: str,
        extra_metadata: dict[str, Any] | None = None,
    ) -> tuple[dict[str, Any], str]:
        if wf.spent_usd >= wf.budget_usd:
            raise WorkflowError(
                f"Workflow budget exhausted (spent=${wf.spent_usd:.6f} >= budget=${wf.budget_usd:.6f})."
            )

        agent = self.agents.get_agent(agent_id)
        execution_id = str(uuid.uuid4())
        req = ModelRequest(
            agent_id=agent.agent_id,
            step_name=step_id,
            system_prompt=f"Role: {agent.role}. Follow CloudForge repo skills strictly.",
            user_prompt=user_prompt,
            model_id=agent.model_id,
            timeout_s=self.config.step_timeout_s,
            metadata={
                "task_description": wf.task_description,
                "selected_skills": wf.selected_skills,
                **(extra_metadata or {}),
            },
        )

        try:
            with self.tracer.start_span(
                f"agent.invoke.{step_id}",
                {
                    "workflow.id": wf.id,
                    "agent.id": agent.agent_id,
                    "step.id": step_id,
                    "provider.name": self.provider.provider_name,
                    "model.id": agent.model_id,
                },
            ) as span:
                res = await self.provider.generate_structured(req)
                span.set_attribute("tokens.total", res.usage.total_tokens)
                span.set_attribute("cost.usd", res.estimated_cost_usd)
                span.set_attribute("duration.ms", res.duration_ms)
        except ProviderError as exc:
            self.repo.record_execution(
                ExecutionContractView(
                    execution_id=execution_id,
                    workflow_id=wf.id,
                    step_id=step_id,
                    agent_id=agent.agent_id,
                    agent_version=agent.version,
                    task_description=task_description,
                    input_context_refs=input_refs,
                    selected_skills=wf.selected_skills or agent.skills,
                    allowed_tools=agent.allowed_tools,
                    model_config_snapshot={"provider": self.provider.provider_name, "model_id": agent.model_id},
                    status="FAILED",
                    output_artifact_refs=[],
                    token_usage={"input_tokens": 0, "output_tokens": 0, "total_tokens": 0},
                    estimated_cost_usd=0.0,
                    duration_ms=0,
                    error_info={"error": str(exc)},
                    created_at=datetime.now(timezone.utc),
                )
            )
            raise WorkflowError(str(exc)) from exc

        artifact = self.artifacts.save_text_artifact(
            workflow_id=wf.id,
            artifact_type=f"{step_id}_output",
            title=f"{agent.name} ({step_id})",
            content=res.raw_text,
            summary=str(res.structured_output.get("summary") or res.structured_output.get("proposal_summary") or step_id),
            extension="json",
        )

        self.repo.record_execution(
            ExecutionContractView(
                execution_id=execution_id,
                workflow_id=wf.id,
                step_id=step_id,
                agent_id=agent.agent_id,
                agent_version=agent.version,
                task_description=task_description,
                input_context_refs=input_refs,
                selected_skills=wf.selected_skills or agent.skills,
                allowed_tools=agent.allowed_tools,
                model_config_snapshot={"provider": res.provider_name, "model_id": res.model_id},
                status="SUCCEEDED",
                output_artifact_refs=[artifact.id],
                token_usage={
                    "input_tokens": res.usage.input_tokens,
                    "output_tokens": res.usage.output_tokens,
                    "total_tokens": res.usage.total_tokens,
                },
                estimated_cost_usd=res.estimated_cost_usd,
                duration_ms=res.duration_ms,
                created_at=datetime.now(timezone.utc),
            )
        )
        self.repo.update_workflow(wf.id, spent_usd_delta=res.estimated_cost_usd)
        return res.structured_output, artifact.id

    def create_workflow(self, req: WorkflowCreateRequest) -> WorkflowSummary:
        return self.repo.create_workflow(
            title=req.title,
            task_description=req.task_description,
            mode=req.mode,
            budget_usd=req.budget_usd,
        )

    def get_workflow_detail(self, workflow_id: str) -> WorkflowDetailResponse | None:
        wf = self.repo.get_workflow(workflow_id)
        if wf is None:
            return None
        return WorkflowDetailResponse(
            workflow=wf,
            checkpoints=self.repo.list_checkpoints(workflow_id),
            executions=self.repo.list_executions(workflow_id),
            artifacts=self.repo.list_artifacts(workflow_id),
            approvals=self.repo.list_approvals(workflow_id=workflow_id),
        )

    async def start_workflow(self, workflow_id: str) -> WorkflowDetailResponse:
        wf = self.repo.get_workflow(workflow_id)
        if wf is None:
            raise WorkflowError(f"Workflow {workflow_id} not found.")
        if wf.state != WorkflowState.RECEIVED:
            raise WorkflowError(f"Workflow must be in RECEIVED state to start (currently {wf.state.value}).")

        return await self._run_analyzing_and_planning(wf)

    async def _run_analyzing_and_planning(self, wf: WorkflowSummary) -> WorkflowDetailResponse:
        try:
            if wf.state in (WorkflowState.RECEIVED, WorkflowState.FAILED):
                wf = self._transition(wf, WorkflowState.ANALYZING, step_name="analyze_requirements")
                selected_skills = self.skills.select_skills(wf.task_description, top_k=3)
                planner_id = "architect-agent" if wf.mode == "multi_agent" else "single-agent-generalist"
                planner = self.agents.get_agent(planner_id)

                readme_excerpt = self.tools.execute_tool(
                    workflow_id=wf.id,
                    execution_id=None,
                    agent=planner,
                    tool_name="read_file_range",
                    args={"relative_path": "README.md", "start_line": 1, "end_line": 30},
                )
                repo_tree = self.tools.execute_tool(
                    workflow_id=wf.id,
                    execution_id=None,
                    agent=planner,
                    tool_name="list_files",
                    args={"relative_dir": "docs", "max_depth": 2},
                )
                context_art = self.artifacts.save_text_artifact(
                    workflow_id=wf.id,
                    artifact_type="context_bundle",
                    title="Repository Context Bundle",
                    content=f"{readme_excerpt}\n\n{repo_tree}",
                    summary=f"Selected skills: {selected_skills}",
                    extension="txt",
                )
                wf = self._transition(
                    wf,
                    WorkflowState.PLANNING,
                    step_name="planning",
                    selected_skills=selected_skills,
                    payload={"context_artifact_id": context_art.id},
                )
            else:
                context_art = self.repo.list_artifacts(wf.id)[0]

            planner_id = "architect-agent" if wf.mode == "multi_agent" else "single-agent-generalist"
            plan_data, plan_art_id = await self._invoke_agent(
                wf=self.repo.get_workflow(wf.id) or wf,
                step_id=f"plan_rev_{wf.revision_count}",
                agent_id=planner_id,
                task_description=f"Produce implementation plan and file ownership for: {wf.task_description}",
                input_refs=[context_art.id],
                user_prompt=f"Task: {wf.task_description}\nSkills: {wf.selected_skills}",
            )
            ownership = plan_data.get("file_ownership") or {}
            wf = self.repo.get_workflow(wf.id) or wf
            wf = self._transition(
                wf,
                WorkflowState.AWAITING_PLAN_APPROVAL,
                step_name="await_plan_approval",
                file_ownership=ownership,
                payload={"plan_artifact_id": plan_art_id},
            )
            self.repo.create_approval_request(
                workflow_id=wf.id,
                gate=ApprovalGate.PLAN_APPROVAL,
                requested_by_agent=planner_id,
                artifact_id=plan_art_id,
                summary=str(plan_data.get("summary", "Implementation plan awaiting approval")),
            )
        except Exception as exc:
            current = self.repo.get_workflow(wf.id)
            if current and current.state not in (WorkflowState.COMPLETED, WorkflowState.CANCELLED, WorkflowState.FAILED):
                self._transition(
                    current,
                    WorkflowState.FAILED,
                    step_name="fail_on_planning",
                    last_error=str(exc),
                )
        return self.get_workflow_detail(wf.id)  # type: ignore[return-value]

    async def decide_approval(
        self,
        *,
        approval_id: str,
        decision: str,
        actor: str,
        comment: str,
    ) -> WorkflowDetailResponse:
        status_enum = ApprovalStatus(decision)
        updated = self.repo.decide_approval(
            approval_id=approval_id,
            decision=status_enum,
            actor=actor,
            comment=comment,
        )
        wf = self.repo.get_workflow(updated.workflow_id)
        if wf is None:
            raise WorkflowError(f"Workflow {updated.workflow_id} not found.")

        if updated.gate == ApprovalGate.PLAN_APPROVAL:
            if status_enum == ApprovalStatus.REJECTED:
                self._transition(wf, WorkflowState.CANCELLED, step_name="plan_rejected")
                return self.get_workflow_detail(wf.id)  # type: ignore[return-value]
            if status_enum == ApprovalStatus.APPROVED:
                return await self._execute_after_plan_approval(wf)

        if updated.gate == ApprovalGate.FINAL_ACCEPTANCE:
            if status_enum == ApprovalStatus.APPROVED:
                self._transition(wf, WorkflowState.COMPLETED, step_name="acceptance_approved")
            elif status_enum == ApprovalStatus.REJECTED:
                self._transition(wf, WorkflowState.CANCELLED, step_name="acceptance_rejected")
            elif status_enum == ApprovalStatus.REVISION_REQUESTED:
                if wf.revision_count >= self.config.max_revisions:
                    self._transition(
                        wf,
                        WorkflowState.FAILED,
                        step_name="revision_limit_exceeded",
                        last_error=f"Exceeded max_revisions ({self.config.max_revisions}).",
                    )
                else:
                    wf = self.repo.update_workflow(wf.id, revision_delta=1)
                    wf = self._transition(wf, WorkflowState.PLANNING, step_name="revision_replan")
                    return await self._run_analyzing_and_planning(wf)

        return self.get_workflow_detail(wf.id)  # type: ignore[return-value]

    async def _execute_after_plan_approval(self, wf: WorkflowSummary) -> WorkflowDetailResponse:
        try:
            wf = self._transition(wf, WorkflowState.DECOMPOSING, step_name="decompose_and_check_conflicts")
            conflicts = validate_non_overlapping_ownership(wf.file_ownership)
            if conflicts:
                raise WorkflowError(f"FILE_OWNERSHIP_CONFLICT: Overlapping files across agents: {conflicts}")

            wf = self._transition(wf, WorkflowState.EXECUTING, step_name="execute_specialists")
            artifacts = self.repo.list_artifacts(wf.id)
            plan_refs = [a.id for a in artifacts if "plan" in a.artifact_type][-1:]
            exec_artifact_refs: list[str] = []

            if wf.mode == "multi_agent":
                for specialist_id in ("backend-agent", "frontend-agent"):
                    owned = wf.file_ownership.get(specialist_id, [])
                    if not owned:
                        continue
                    step_key = f"exec_{specialist_id}"
                    idemp = f"{wf.id}:{step_key}:{wf.revision_count}:1"
                    if self.repo.has_checkpoint(idemp):
                        continue
                    _, out_art_id = await self._invoke_agent(
                        wf=self.repo.get_workflow(wf.id) or wf,
                        step_id=step_key,
                        agent_id=specialist_id,
                        task_description=f"Implement {specialist_id} changes for owned files: {owned}",
                        input_refs=plan_refs,
                        user_prompt=f"Task: {wf.task_description}\nOwned files: {owned}",
                        extra_metadata={"owned_files": owned},
                    )
                    exec_artifact_refs.append(out_art_id)
                    self.repo.save_checkpoint(
                        workflow_id=wf.id,
                        idempotency_key=idemp,
                        from_state=WorkflowState.EXECUTING.value,
                        to_state=WorkflowState.EXECUTING.value,
                        step_name=step_key,
                        payload={"artifact_id": out_art_id},
                    )
            else:
                step_key = "exec_single_agent"
                _, out_art_id = await self._invoke_agent(
                    wf=self.repo.get_workflow(wf.id) or wf,
                    step_id=step_key,
                    agent_id="single-agent-generalist",
                    task_description="Single-agent combined implementation step",
                    input_refs=plan_refs,
                    user_prompt=f"Task: {wf.task_description}",
                )
                exec_artifact_refs.append(out_art_id)

            wf = self.repo.get_workflow(wf.id) or wf
            wf = self._transition(wf, WorkflowState.TESTING, step_name="run_verification_checks")
            test_report = self.artifacts.save_text_artifact(
                workflow_id=wf.id,
                artifact_type="verification_checks",
                title="Required Verification Gate Commands",
                content=json.dumps(
                    {
                        "go_checks": ["gofmt -l .", "go vet ./...", "go test -count=1 -race ./..."],
                        "web_checks": ["npm run typecheck", "npm test", "npx playwright test"],
                        "produced_artifacts": exec_artifact_refs,
                    },
                    indent=2,
                ),
                summary="Verification checklist prepared for QA & Security Reviewer",
                extension="json",
            )

            wf = self._transition(wf, WorkflowState.REVIEWING, step_name="security_and_qa_review")
            reviewer_id = "qa-security-reviewer" if wf.mode == "multi_agent" else "single-agent-generalist"
            review_data, review_art_id = await self._invoke_agent(
                wf=self.repo.get_workflow(wf.id) or wf,
                step_id="review_step",
                agent_id=reviewer_id,
                task_description="Audit authorization scopes, BFF CSRF rules, and test checklist",
                input_refs=[*exec_artifact_refs, test_report.id],
                user_prompt=f"Review proposals for task: {wf.task_description}",
            )

            wf = self.repo.get_workflow(wf.id) or wf
            wf = self._transition(
                wf,
                WorkflowState.AWAITING_ACCEPTANCE,
                step_name="await_final_acceptance",
                payload={"review_artifact_id": review_art_id},
            )
            self.repo.create_approval_request(
                workflow_id=wf.id,
                gate=ApprovalGate.FINAL_ACCEPTANCE,
                requested_by_agent=reviewer_id,
                artifact_id=review_art_id,
                summary=f"Review verdict: {review_data.get('verdict', 'READY')}",
            )
        except Exception as exc:
            current = self.repo.get_workflow(wf.id)
            if current and current.state not in (WorkflowState.COMPLETED, WorkflowState.CANCELLED, WorkflowState.FAILED):
                self._transition(
                    current,
                    WorkflowState.FAILED,
                    step_name="fail_during_execution",
                    last_error=str(exc),
                )
        return self.get_workflow_detail(wf.id)  # type: ignore[return-value]

    async def resume_workflow(self, workflow_id: str) -> WorkflowDetailResponse:
        wf = self.repo.get_workflow(workflow_id)
        if wf is None:
            raise WorkflowError(f"Workflow {workflow_id} not found.")
        if wf.state != WorkflowState.FAILED:
            raise WorkflowError(f"Only FAILED workflows can be resumed (currently {wf.state.value}).")

        wf = self.repo.update_workflow(wf.id, last_error=None)
        if not wf.file_ownership:
            return await self._run_analyzing_and_planning(wf)

        wf = self._transition(wf, WorkflowState.DECOMPOSING, step_name="resume_from_checkpoint")
        # Clear FAILED -> DECOMPOSING -> EXECUTING cleanly inside _execute_after_plan_approval path
        conflicts = validate_non_overlapping_ownership(wf.file_ownership)
        if conflicts:
            self._transition(
                wf,
                WorkflowState.FAILED,
                step_name="resume_conflict",
                last_error=f"FILE_OWNERSHIP_CONFLICT: {conflicts}",
            )
            return self.get_workflow_detail(wf.id)  # type: ignore[return-value]

        # Proceed directly to executing remaining specialist checkpoints
        wf = self._transition(wf, WorkflowState.EXECUTING, step_name="resume_executing")
        return await self._continue_from_executing(wf)

    async def _continue_from_executing(self, wf: WorkflowSummary) -> WorkflowDetailResponse:
        try:
            artifacts = self.repo.list_artifacts(wf.id)
            plan_refs = [a.id for a in artifacts if "plan" in a.artifact_type][-1:]
            exec_artifact_refs = [a.id for a in artifacts if a.artifact_type.startswith("exec_")]

            for specialist_id in ("backend-agent", "frontend-agent"):
                owned = wf.file_ownership.get(specialist_id, [])
                if not owned:
                    continue
                step_key = f"exec_{specialist_id}"
                idemp = f"{wf.id}:{step_key}:{wf.revision_count}:1"
                if self.repo.has_checkpoint(idemp):
                    continue
                _, out_art_id = await self._invoke_agent(
                    wf=self.repo.get_workflow(wf.id) or wf,
                    step_id=step_key,
                    agent_id=specialist_id,
                    task_description=f"Resumed {specialist_id} step for: {owned}",
                    input_refs=plan_refs,
                    user_prompt=f"Task: {wf.task_description}\nOwned files: {owned}",
                    extra_metadata={"owned_files": owned},
                )
                exec_artifact_refs.append(out_art_id)
                self.repo.save_checkpoint(
                    workflow_id=wf.id,
                    idempotency_key=idemp,
                    from_state=WorkflowState.EXECUTING.value,
                    to_state=WorkflowState.EXECUTING.value,
                    step_name=step_key,
                    payload={"artifact_id": out_art_id},
                )

            wf = self.repo.get_workflow(wf.id) or wf
            wf = self._transition(wf, WorkflowState.TESTING, step_name="resumed_testing")
            wf = self._transition(wf, WorkflowState.REVIEWING, step_name="resumed_reviewing")
            review_data, review_art_id = await self._invoke_agent(
                wf=self.repo.get_workflow(wf.id) or wf,
                step_id="review_step",
                agent_id="qa-security-reviewer",
                task_description="Audit resumed workflow outputs",
                input_refs=exec_artifact_refs,
                user_prompt=f"Review resumed outputs for: {wf.task_description}",
            )
            wf = self.repo.get_workflow(wf.id) or wf
            wf = self._transition(
                wf,
                WorkflowState.AWAITING_ACCEPTANCE,
                step_name="resumed_await_acceptance",
                payload={"review_artifact_id": review_art_id},
            )
            self.repo.create_approval_request(
                workflow_id=wf.id,
                gate=ApprovalGate.FINAL_ACCEPTANCE,
                requested_by_agent="qa-security-reviewer",
                artifact_id=review_art_id,
                summary=f"Review verdict: {review_data.get('verdict', 'READY')}",
            )
        except Exception as exc:
            current = self.repo.get_workflow(wf.id)
            if current and current.state not in (WorkflowState.COMPLETED, WorkflowState.CANCELLED, WorkflowState.FAILED):
                self._transition(current, WorkflowState.FAILED, step_name="resume_failed", last_error=str(exc))
        return self.get_workflow_detail(wf.id)  # type: ignore[return-value]

    def cancel_workflow(self, workflow_id: str, reason: str = "Cancelled by operator") -> WorkflowDetailResponse:
        wf = self.repo.get_workflow(workflow_id)
        if wf is None:
            raise WorkflowError(f"Workflow {workflow_id} not found.")
        self._transition(
            wf,
            WorkflowState.CANCELLED,
            step_name="manual_cancel",
            last_error=reason,
        )
        return self.get_workflow_detail(wf.id)  # type: ignore[return-value]
