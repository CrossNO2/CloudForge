"""FastAPI Control Plane entrypoint for CloudForge Hybrid Agent Hub."""

from __future__ import annotations

from contextlib import asynccontextmanager
from typing import Any

from fastapi import FastAPI, HTTPException, Query
from fastapi.middleware.cors import CORSMiddleware

from .artifacts import ArtifactStore
from .config import AgentHubConfig
from .db import AgentHubRepository
from .models import (
    AgentSpec,
    ApprovalDecisionRequest,
    ApprovalRequestView,
    McpServerSummary,
    SkillSummary,
    TelemetrySummaryResponse,
    WorkflowCreateRequest,
    WorkflowDetailResponse,
    WorkflowSummary,
    WorkflowTracesResponse,
)
from .orchestrator import WorkflowError, WorkflowOrchestrator
from .providers import GeminiModelProvider, MockModelProvider, ModelProvider
from .registries import AgentRegistry, McpRegistry, SkillRegistry
from .telemetry import WorkflowTracer
from .tools import ToolExecutor


class AppContainer:
    def __init__(self, config: AgentHubConfig, provider_override: ModelProvider | None = None) -> None:
        self.config = config
        self.repo = AgentHubRepository(config)
        self.artifacts = ArtifactStore(config.artifacts_dir, self.repo)
        self.agents = AgentRegistry(model_id=config.gemini_model)
        self.skills = SkillRegistry(config.repo_root)
        self.mcp_servers = McpRegistry()
        self.tools = ToolExecutor(config, self.repo)
        self.tracer = WorkflowTracer()
        if provider_override is not None:
            self.provider: ModelProvider = provider_override
        elif config.provider == "gemini":
            self.provider = GeminiModelProvider(api_key=config.gemini_api_key)
        else:
            self.provider = MockModelProvider()

        self.orchestrator = WorkflowOrchestrator(
            config=config,
            repo=self.repo,
            artifacts=self.artifacts,
            agent_registry=self.agents,
            skill_registry=self.skills,
            tool_executor=self.tools,
            provider=self.provider,
            tracer=self.tracer,
        )


def create_app(
    config: AgentHubConfig | None = None,
    provider_override: ModelProvider | None = None,
) -> FastAPI:
    cfg = config or AgentHubConfig.from_env()
    container = AppContainer(cfg, provider_override=provider_override)

    @asynccontextmanager
    async def lifespan(_app: FastAPI):
        container.repo.ensure_database_and_migrate()
        yield

    app = FastAPI(
        title="CloudForge Hybrid AI Agent Hub API",
        version="0.1.0",
        description="Reusable AI Agent Control Plane & Checkpointed Workflow Engine (decoupled from ClubHub).",
        lifespan=lifespan,
    )
    app.state.container = container

    app.add_middleware(
        CORSMiddleware,
        allow_origins=["http://localhost:3001", "http://127.0.0.1:3001"],
        allow_credentials=True,
        allow_methods=["*"],
        allow_headers=["*"],
    )

    @app.get("/healthz")
    def healthz() -> dict[str, str]:
        return {"status": "ok", "service": "agent-hub-api"}

    @app.get("/readyz")
    def readyz() -> dict[str, Any]:
        ok = container.repo.ping()
        return {"status": "ready" if ok else "degraded", "database": cfg.pg_db, "provider": container.provider.provider_name}

    @app.get("/api/v1/agents", response_model=list[AgentSpec])
    def list_agents() -> list[AgentSpec]:
        return container.agents.list_agents()

    @app.get("/api/v1/skills", response_model=list[SkillSummary])
    def list_skills() -> list[SkillSummary]:
        return container.skills.list_skills()

    @app.get("/api/v1/mcp-servers", response_model=list[McpServerSummary])
    def list_mcp_servers() -> list[McpServerSummary]:
        return container.mcp_servers.list_servers()

    @app.post("/api/v1/workflows", response_model=WorkflowSummary, status_code=201)
    def create_workflow(req: WorkflowCreateRequest) -> WorkflowSummary:
        return container.orchestrator.create_workflow(req)

    @app.get("/api/v1/workflows", response_model=list[WorkflowSummary])
    def list_workflows() -> list[WorkflowSummary]:
        return container.repo.list_workflows()

    @app.get("/api/v1/workflows/{workflow_id}", response_model=WorkflowDetailResponse)
    def get_workflow(workflow_id: str) -> WorkflowDetailResponse:
        detail = container.orchestrator.get_workflow_detail(workflow_id)
        if detail is None:
            raise HTTPException(status_code=404, detail="Workflow not found.")
        return detail

    @app.post("/api/v1/workflows/{workflow_id}/start", response_model=WorkflowDetailResponse)
    async def start_workflow(workflow_id: str) -> WorkflowDetailResponse:
        try:
            return await container.orchestrator.start_workflow(workflow_id)
        except WorkflowError as exc:
            raise HTTPException(status_code=409, detail=str(exc)) from exc

    @app.post("/api/v1/workflows/{workflow_id}/resume", response_model=WorkflowDetailResponse)
    async def resume_workflow(workflow_id: str) -> WorkflowDetailResponse:
        try:
            return await container.orchestrator.resume_workflow(workflow_id)
        except WorkflowError as exc:
            raise HTTPException(status_code=409, detail=str(exc)) from exc

    @app.post("/api/v1/workflows/{workflow_id}/cancel", response_model=WorkflowDetailResponse)
    def cancel_workflow(workflow_id: str) -> WorkflowDetailResponse:
        try:
            return container.orchestrator.cancel_workflow(workflow_id)
        except WorkflowError as exc:
            raise HTTPException(status_code=409, detail=str(exc)) from exc

    @app.get("/api/v1/approvals", response_model=list[ApprovalRequestView])
    def list_approvals(
        workflow_id: str | None = Query(default=None),
        status: str | None = Query(default=None),
    ) -> list[ApprovalRequestView]:
        return container.repo.list_approvals(workflow_id=workflow_id, status=status)

    @app.post("/api/v1/approvals/{approval_id}/decide", response_model=WorkflowDetailResponse)
    async def decide_approval(approval_id: str, req: ApprovalDecisionRequest) -> WorkflowDetailResponse:
        try:
            return await container.orchestrator.decide_approval(
                approval_id=approval_id,
                decision=req.decision,
                actor=req.actor,
                comment=req.comment,
            )
        except (ValueError, WorkflowError) as exc:
            raise HTTPException(status_code=409, detail=str(exc)) from exc

    @app.get("/api/v1/artifacts/{artifact_id}")
    def get_artifact(artifact_id: str) -> dict[str, Any]:
        found = container.artifacts.read_artifact_content(artifact_id)
        if found is None:
            raise HTTPException(status_code=404, detail="Artifact not found.")
        meta, content = found
        return {"metadata": meta.model_dump(mode="json"), "content": content}

    @app.get("/api/v1/telemetry/summary", response_model=TelemetrySummaryResponse)
    def get_telemetry_summary() -> TelemetrySummaryResponse:
        return TelemetrySummaryResponse(**container.repo.get_telemetry_summary())

    @app.get("/api/v1/workflows/{workflow_id}/traces", response_model=WorkflowTracesResponse)
    def get_workflow_traces(workflow_id: str) -> WorkflowTracesResponse:
        detail = container.orchestrator.get_workflow_detail(workflow_id)
        if detail is None:
            raise HTTPException(status_code=404, detail="Workflow not found.")
        otel_spans = container.tracer.get_spans_for_workflow(workflow_id)
        execution_spans = [
            {
                "execution_id": ex.execution_id,
                "step_id": ex.step_id,
                "agent_id": ex.agent_id,
                "status": ex.status,
                "duration_ms": ex.duration_ms,
                "token_usage": ex.token_usage,
                "estimated_cost_usd": ex.estimated_cost_usd,
                "created_at": ex.created_at.isoformat(),
            }
            for ex in detail.executions
        ]
        return WorkflowTracesResponse(
            workflow_id=workflow_id,
            otel_spans=otel_spans,
            execution_spans=execution_spans,
        )

    return app


app = create_app()
