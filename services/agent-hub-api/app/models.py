"""Pydantic v2 contracts for workflows, checkpoints, executions, artifacts, and HITL approvals."""

from __future__ import annotations

from datetime import datetime
from enum import Enum
from typing import Any, Literal

from pydantic import BaseModel, Field


class WorkflowState(str, Enum):
    RECEIVED = "RECEIVED"
    ANALYZING = "ANALYZING"
    PLANNING = "PLANNING"
    AWAITING_PLAN_APPROVAL = "AWAITING_PLAN_APPROVAL"
    DECOMPOSING = "DECOMPOSING"
    EXECUTING = "EXECUTING"
    TESTING = "TESTING"
    REVIEWING = "REVIEWING"
    AWAITING_ACCEPTANCE = "AWAITING_ACCEPTANCE"
    COMPLETED = "COMPLETED"
    FAILED = "FAILED"
    CANCELLED = "CANCELLED"


class ApprovalGate(str, Enum):
    PLAN_APPROVAL = "PLAN_APPROVAL"
    FINAL_ACCEPTANCE = "FINAL_ACCEPTANCE"


class ApprovalStatus(str, Enum):
    PENDING = "PENDING"
    APPROVED = "APPROVED"
    REJECTED = "REJECTED"
    REVISION_REQUESTED = "REVISION_REQUESTED"


class AgentSpec(BaseModel):
    agent_id: str
    name: str
    version: str
    role: str
    description: str
    model_id: str
    skills: list[str]
    allowed_tools: list[str]
    status: Literal["ACTIVE", "DISABLED"] = "ACTIVE"


class SkillSummary(BaseModel):
    name: str
    version: str
    description: str
    activation_conditions: list[str]
    allowed_tags: list[str]
    valid: bool = True


class McpServerSummary(BaseModel):
    server_id: str
    description: str
    transport: str
    permission_mode: Literal["READ_ONLY"] = "READ_ONLY"
    tools: list[str]
    status: Literal["CONFIGURED"] = "CONFIGURED"


class WorkflowCreateRequest(BaseModel):
    title: str = Field(min_length=3, max_length=200)
    task_description: str = Field(min_length=5, max_length=4000)
    mode: Literal["multi_agent", "single_agent"] = "multi_agent"
    budget_usd: float = Field(default=0.50, gt=0.0, le=10.0)


class ApprovalDecisionRequest(BaseModel):
    decision: Literal["APPROVED", "REJECTED", "REVISION_REQUESTED"]
    actor: str = Field(default="Cross", min_length=1, max_length=120)
    comment: str = Field(min_length=2, max_length=1000)


class WorkflowSummary(BaseModel):
    id: str
    title: str
    task_description: str
    mode: Literal["multi_agent", "single_agent"]
    state: WorkflowState
    selected_skills: list[str]
    file_ownership: dict[str, list[str]]
    budget_usd: float
    spent_usd: float
    step_count: int
    revision_count: int
    last_error: str | None = None
    created_at: datetime
    updated_at: datetime


class CheckpointView(BaseModel):
    id: str
    workflow_id: str
    idempotency_key: str
    from_state: str | None = None
    to_state: str
    step_name: str
    payload: dict[str, Any]
    created_at: datetime


class ExecutionContractView(BaseModel):
    execution_id: str
    workflow_id: str
    step_id: str
    agent_id: str
    agent_version: str
    task_description: str
    input_context_refs: list[str]
    selected_skills: list[str]
    allowed_tools: list[str]
    model_config_snapshot: dict[str, Any]
    status: str
    output_artifact_refs: list[str]
    token_usage: dict[str, int]
    estimated_cost_usd: float
    duration_ms: int
    error_info: dict[str, Any] | None = None
    approval_id: str | None = None
    created_at: datetime


class ArtifactView(BaseModel):
    id: str
    workflow_id: str
    artifact_type: str
    title: str
    sha256: str
    byte_size: int
    summary: str
    storage_path: str
    created_at: datetime


class ApprovalRequestView(BaseModel):
    id: str
    workflow_id: str
    gate: ApprovalGate
    status: ApprovalStatus
    requested_by_agent: str
    artifact_id: str | None = None
    summary: str
    decided_by: str | None = None
    decision_comment: str | None = None
    created_at: datetime
    decided_at: datetime | None = None


class WorkflowDetailResponse(BaseModel):
    workflow: WorkflowSummary
    checkpoints: list[CheckpointView]
    executions: list[ExecutionContractView]
    artifacts: list[ArtifactView]
    approvals: list[ApprovalRequestView]


class AgentTelemetryBreakdown(BaseModel):
    agent_id: str
    executions: int
    succeeded: int
    failed: int
    total_tokens: int
    total_cost_usd: float
    avg_duration_ms: float


class TelemetrySummaryResponse(BaseModel):
    workflows_total: int
    workflows_completed: int
    workflows_failed: int
    workflows_active: int
    total_executions: int
    total_input_tokens: int
    total_output_tokens: int
    total_tokens: int
    total_cost_usd: float
    tool_calls_ok: int
    tool_calls_denied: int
    tool_calls_error: int
    by_agent: list[AgentTelemetryBreakdown]


class WorkflowTracesResponse(BaseModel):
    workflow_id: str
    otel_spans: list[dict[str, Any]]
    execution_spans: list[dict[str, Any]]
