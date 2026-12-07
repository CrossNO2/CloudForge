"""Isolated PostgreSQL repository managing agent_hub_db migrations, workflows, and audits."""

from __future__ import annotations

import json
import uuid
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

import psycopg
from psycopg.rows import dict_row

from .config import AgentHubConfig
from .models import (
    ApprovalGate,
    ApprovalRequestView,
    ApprovalStatus,
    ArtifactView,
    CheckpointView,
    ExecutionContractView,
    WorkflowState,
    WorkflowSummary,
)
from .security import redact_secrets


class AgentHubRepository:
    """Repository backed strictly by the dedicated agent_hub_db logical PostgreSQL database."""

    def __init__(self, config: AgentHubConfig) -> None:
        self.config = config
        self.migrations_dir = Path(__file__).resolve().parents[1] / "migrations"

    def _connect(self, dbname: str | None = None) -> psycopg.Connection:
        return psycopg.connect(
            host=self.config.pg_host,
            port=self.config.pg_port,
            dbname=dbname or self.config.pg_db,
            user=self.config.pg_user,
            password=self.config.pg_password,
            connect_timeout=5,
            autocommit=True,
            row_factory=dict_row,
        )

    def ensure_database_and_migrate(self) -> None:
        """Create isolated agent_hub_db if absent and apply 000001 schema idempotently."""
        with self._connect("postgres") as maint:
            exists = maint.execute(
                "SELECT 1 FROM pg_database WHERE datname = %s",
                (self.config.pg_db,),
            ).fetchone()
            if not exists:
                maint.execute(f'CREATE DATABASE "{self.config.pg_db}"')

        up_sql = (self.migrations_dir / "000001_init_agent_hub.up.sql").read_text(encoding="utf-8")
        with self._connect(self.config.pg_db) as conn:
            conn.execute(up_sql)

    def ping(self) -> bool:
        with self._connect(self.config.pg_db) as conn:
            row = conn.execute("SELECT 1 AS ok").fetchone()
            return bool(row and row["ok"] == 1)

    def create_workflow(
        self,
        *,
        title: str,
        task_description: str,
        mode: str,
        budget_usd: float,
    ) -> WorkflowSummary:
        wf_id = str(uuid.uuid4())
        now = datetime.now(timezone.utc)
        with self._connect() as conn:
            row = conn.execute(
                """
                INSERT INTO workflows (
                    id, title, task_description, mode, state,
                    selected_skills, file_ownership, budget_usd,
                    spent_usd, step_count, revision_count, created_at, updated_at
                )
                VALUES (%s, %s, %s, %s, %s, '[]'::jsonb, '{}'::jsonb, %s, 0, 0, 0, %s, %s)
                RETURNING *
                """,
                (
                    wf_id,
                    redact_secrets(title),
                    redact_secrets(task_description),
                    mode,
                    WorkflowState.RECEIVED.value,
                    budget_usd,
                    now,
                    now,
                ),
            ).fetchone()
        return self._to_workflow(row)

    def get_workflow(self, workflow_id: str) -> WorkflowSummary | None:
        with self._connect() as conn:
            row = conn.execute("SELECT * FROM workflows WHERE id = %s", (workflow_id,)).fetchone()
        return self._to_workflow(row) if row else None

    def list_workflows(self, limit: int = 50) -> list[WorkflowSummary]:
        with self._connect() as conn:
            rows = conn.execute(
                "SELECT * FROM workflows ORDER BY created_at DESC LIMIT %s",
                (limit,),
            ).fetchall()
        return [self._to_workflow(r) for r in rows]

    def update_workflow(
        self,
        workflow_id: str,
        *,
        state: WorkflowState | None = None,
        selected_skills: list[str] | None = None,
        file_ownership: dict[str, list[str]] | None = None,
        spent_usd_delta: float = 0.0,
        step_delta: int = 0,
        revision_delta: int = 0,
        last_error: str | None = "__KEEP__",
    ) -> WorkflowSummary:
        current = self.get_workflow(workflow_id)
        if current is None:
            raise KeyError(f"Workflow {workflow_id} not found")

        new_state = (state or current.state).value
        new_skills = selected_skills if selected_skills is not None else current.selected_skills
        new_ownership = file_ownership if file_ownership is not None else current.file_ownership
        new_spent = round(current.spent_usd + spent_usd_delta, 6)
        new_steps = current.step_count + step_delta
        new_revisions = current.revision_count + revision_delta
        new_error = current.last_error if last_error == "__KEEP__" else (redact_secrets(last_error) if last_error else None)

        with self._connect() as conn:
            row = conn.execute(
                """
                UPDATE workflows
                SET state = %s,
                    selected_skills = %s::jsonb,
                    file_ownership = %s::jsonb,
                    spent_usd = %s,
                    step_count = %s,
                    revision_count = %s,
                    last_error = %s,
                    updated_at = %s
                WHERE id = %s
                RETURNING *
                """,
                (
                    new_state,
                    json.dumps(new_skills),
                    json.dumps(new_ownership),
                    new_spent,
                    new_steps,
                    new_revisions,
                    new_error,
                    datetime.now(timezone.utc),
                    workflow_id,
                ),
            ).fetchone()
        return self._to_workflow(row)

    def has_checkpoint(self, idempotency_key: str) -> CheckpointView | None:
        with self._connect() as conn:
            row = conn.execute(
                "SELECT * FROM workflow_checkpoints WHERE idempotency_key = %s",
                (idempotency_key,),
            ).fetchone()
        return self._to_checkpoint(row) if row else None

    def save_checkpoint(
        self,
        *,
        workflow_id: str,
        idempotency_key: str,
        from_state: str | None,
        to_state: str,
        step_name: str,
        payload: dict[str, Any] | None = None,
    ) -> CheckpointView:
        existing = self.has_checkpoint(idempotency_key)
        if existing is not None:
            return existing

        cp_id = str(uuid.uuid4())
        now = datetime.now(timezone.utc)
        with self._connect() as conn:
            row = conn.execute(
                """
                INSERT INTO workflow_checkpoints (
                    id, workflow_id, idempotency_key, from_state, to_state, step_name, payload, created_at
                )
                VALUES (%s, %s, %s, %s, %s, %s, %s::jsonb, %s)
                RETURNING *
                """,
                (
                    cp_id,
                    workflow_id,
                    idempotency_key,
                    from_state,
                    to_state,
                    step_name,
                    json.dumps(payload or {}),
                    now,
                ),
            ).fetchone()
        return self._to_checkpoint(row)

    def list_checkpoints(self, workflow_id: str) -> list[CheckpointView]:
        with self._connect() as conn:
            rows = conn.execute(
                "SELECT * FROM workflow_checkpoints WHERE workflow_id = %s ORDER BY created_at ASC",
                (workflow_id,),
            ).fetchall()
        return [self._to_checkpoint(r) for r in rows]

    def record_execution(self, execution: ExecutionContractView) -> ExecutionContractView:
        with self._connect() as conn:
            conn.execute(
                """
                INSERT INTO agent_executions (
                    execution_id, workflow_id, step_id, agent_id, agent_version,
                    task_description, input_context_refs, selected_skills, allowed_tools,
                    model_config, status, output_artifact_refs, token_usage,
                    estimated_cost_usd, duration_ms, error_info, approval_id, created_at
                )
                VALUES (
                    %s, %s, %s, %s, %s,
                    %s, %s::jsonb, %s::jsonb, %s::jsonb,
                    %s::jsonb, %s, %s::jsonb, %s::jsonb,
                    %s, %s, %s::jsonb, %s, %s
                )
                """,
                (
                    execution.execution_id,
                    execution.workflow_id,
                    execution.step_id,
                    execution.agent_id,
                    execution.agent_version,
                    redact_secrets(execution.task_description),
                    json.dumps(execution.input_context_refs),
                    json.dumps(execution.selected_skills),
                    json.dumps(execution.allowed_tools),
                    json.dumps(execution.model_config_snapshot),
                    execution.status,
                    json.dumps(execution.output_artifact_refs),
                    json.dumps(execution.token_usage),
                    execution.estimated_cost_usd,
                    execution.duration_ms,
                    json.dumps(execution.error_info) if execution.error_info else None,
                    execution.approval_id,
                    execution.created_at,
                ),
            )
        return execution

    def list_executions(self, workflow_id: str) -> list[ExecutionContractView]:
        with self._connect() as conn:
            rows = conn.execute(
                "SELECT * FROM agent_executions WHERE workflow_id = %s ORDER BY created_at ASC",
                (workflow_id,),
            ).fetchall()
        return [
            ExecutionContractView(
                execution_id=str(r["execution_id"]),
                workflow_id=str(r["workflow_id"]),
                step_id=r["step_id"],
                agent_id=r["agent_id"],
                agent_version=r["agent_version"],
                task_description=r["task_description"],
                input_context_refs=list(r["input_context_refs"]),
                selected_skills=list(r["selected_skills"]),
                allowed_tools=list(r["allowed_tools"]),
                model_config_snapshot=dict(r["model_config"]),
                status=r["status"],
                output_artifact_refs=list(r["output_artifact_refs"]),
                token_usage=dict(r["token_usage"]),
                estimated_cost_usd=float(r["estimated_cost_usd"]),
                duration_ms=int(r["duration_ms"]),
                error_info=dict(r["error_info"]) if r["error_info"] else None,
                approval_id=str(r["approval_id"]) if r["approval_id"] else None,
                created_at=r["created_at"],
            )
            for r in rows
        ]

    def insert_artifact(self, artifact: ArtifactView) -> ArtifactView:
        with self._connect() as conn:
            conn.execute(
                """
                INSERT INTO artifacts (
                    id, workflow_id, artifact_type, title, sha256, byte_size, summary, storage_path, created_at
                )
                VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s)
                """,
                (
                    artifact.id,
                    artifact.workflow_id,
                    artifact.artifact_type,
                    artifact.title,
                    artifact.sha256,
                    artifact.byte_size,
                    redact_secrets(artifact.summary),
                    artifact.storage_path,
                    artifact.created_at,
                ),
            )
        return artifact

    def get_artifact(self, artifact_id: str) -> ArtifactView | None:
        with self._connect() as conn:
            row = conn.execute("SELECT * FROM artifacts WHERE id = %s", (artifact_id,)).fetchone()
        return self._to_artifact(row) if row else None

    def list_artifacts(self, workflow_id: str) -> list[ArtifactView]:
        with self._connect() as conn:
            rows = conn.execute(
                "SELECT * FROM artifacts WHERE workflow_id = %s ORDER BY created_at ASC",
                (workflow_id,),
            ).fetchall()
        return [self._to_artifact(r) for r in rows]

    def create_approval_request(
        self,
        *,
        workflow_id: str,
        gate: ApprovalGate,
        requested_by_agent: str,
        artifact_id: str | None,
        summary: str,
    ) -> ApprovalRequestView:
        approval_id = str(uuid.uuid4())
        now = datetime.now(timezone.utc)
        with self._connect() as conn:
            row = conn.execute(
                """
                INSERT INTO approval_requests (
                    id, workflow_id, gate, status, requested_by_agent, artifact_id, summary, created_at
                )
                VALUES (%s, %s, %s, %s, %s, %s, %s, %s)
                RETURNING *
                """,
                (
                    approval_id,
                    workflow_id,
                    gate.value,
                    ApprovalStatus.PENDING.value,
                    requested_by_agent,
                    artifact_id,
                    redact_secrets(summary),
                    now,
                ),
            ).fetchone()
        return self._to_approval(row)

    def get_approval(self, approval_id: str) -> ApprovalRequestView | None:
        with self._connect() as conn:
            row = conn.execute("SELECT * FROM approval_requests WHERE id = %s", (approval_id,)).fetchone()
        return self._to_approval(row) if row else None

    def list_approvals(self, workflow_id: str | None = None, status: str | None = None) -> list[ApprovalRequestView]:
        clauses: list[str] = []
        params: list[Any] = []
        if workflow_id:
            clauses.append("workflow_id = %s")
            params.append(workflow_id)
        if status:
            clauses.append("status = %s")
            params.append(status)
        where = f"WHERE {' AND '.join(clauses)}" if clauses else ""
        with self._connect() as conn:
            rows = conn.execute(
                f"SELECT * FROM approval_requests {where} ORDER BY created_at DESC",
                params,
            ).fetchall()
        return [self._to_approval(r) for r in rows]

    def decide_approval(
        self,
        *,
        approval_id: str,
        decision: ApprovalStatus,
        actor: str,
        comment: str,
    ) -> ApprovalRequestView:
        now = datetime.now(timezone.utc)
        clean_comment = redact_secrets(comment)
        with self._connect() as conn:
            row = conn.execute(
                """
                UPDATE approval_requests
                SET status = %s,
                    decided_by = %s,
                    decision_comment = %s,
                    decided_at = %s
                WHERE id = %s AND status = 'PENDING'
                RETURNING *
                """,
                (decision.value, actor, clean_comment, now, approval_id),
            ).fetchone()
            if not row:
                raise ValueError("Approval request not found or already decided.")

            conn.execute(
                """
                INSERT INTO approval_audit_logs (
                    id, approval_id, workflow_id, gate, decision, actor, comment, created_at
                )
                VALUES (%s, %s, %s, %s, %s, %s, %s, %s)
                """,
                (
                    str(uuid.uuid4()),
                    approval_id,
                    str(row["workflow_id"]),
                    row["gate"],
                    decision.value,
                    actor,
                    clean_comment,
                    now,
                ),
            )
        return self._to_approval(row)

    def record_tool_audit(
        self,
        *,
        workflow_id: str | None,
        execution_id: str | None,
        agent_id: str,
        tool_name: str,
        status: str,
        latency_ms: float,
        sanitized_args: dict[str, Any],
        error_message: str | None = None,
    ) -> None:
        with self._connect() as conn:
            conn.execute(
                """
                INSERT INTO tool_audit_logs (
                    id, workflow_id, execution_id, agent_id, tool_name, status,
                    latency_ms, sanitized_args, error_message, created_at
                )
                VALUES (%s, %s, %s, %s, %s, %s, %s, %s::jsonb, %s, %s)
                """,
                (
                    str(uuid.uuid4()),
                    workflow_id,
                    execution_id,
                    agent_id,
                    tool_name,
                    status,
                    round(latency_ms, 2),
                    json.dumps(sanitized_args),
                    redact_secrets(error_message) if error_message else None,
                    datetime.now(timezone.utc),
                ),
            )

    def list_tool_audits(self, workflow_id: str) -> list[dict[str, Any]]:
        with self._connect() as conn:
            rows = conn.execute(
                "SELECT * FROM tool_audit_logs WHERE workflow_id = %s ORDER BY created_at ASC",
                (workflow_id,),
            ).fetchall()
        return [dict(r) for r in rows]

    def get_telemetry_summary(self) -> dict[str, Any]:
        with self._connect() as conn:
            wf_row = conn.execute(
                """
                SELECT
                    COUNT(*)::int AS total,
                    COUNT(*) FILTER (WHERE state = 'COMPLETED')::int AS completed,
                    COUNT(*) FILTER (WHERE state = 'FAILED')::int AS failed,
                    COUNT(*) FILTER (WHERE state NOT IN ('COMPLETED', 'FAILED', 'CANCELLED'))::int AS active
                FROM workflows
                """
            ).fetchone() or {}

            ex_row = conn.execute(
                """
                SELECT
                    COUNT(*)::int AS total_executions,
                    COALESCE(SUM((token_usage->>'input_tokens')::bigint), 0)::bigint AS input_tokens,
                    COALESCE(SUM((token_usage->>'output_tokens')::bigint), 0)::bigint AS output_tokens,
                    COALESCE(SUM((token_usage->>'total_tokens')::bigint), 0)::bigint AS total_tokens,
                    COALESCE(SUM(estimated_cost_usd), 0)::double precision AS total_cost_usd
                FROM agent_executions
                """
            ).fetchone() or {}

            tool_row = conn.execute(
                """
                SELECT
                    COUNT(*) FILTER (WHERE status = 'OK')::int AS ok_count,
                    COUNT(*) FILTER (WHERE status = 'DENIED')::int AS denied_count,
                    COUNT(*) FILTER (WHERE status = 'ERROR')::int AS error_count
                FROM tool_audit_logs
                """
            ).fetchone() or {}

            by_agent_rows = conn.execute(
                """
                SELECT
                    agent_id,
                    COUNT(*)::int AS executions,
                    COUNT(*) FILTER (WHERE status = 'SUCCEEDED')::int AS succeeded,
                    COUNT(*) FILTER (WHERE status = 'FAILED')::int AS failed,
                    COALESCE(SUM((token_usage->>'total_tokens')::bigint), 0)::bigint AS total_tokens,
                    COALESCE(SUM(estimated_cost_usd), 0)::double precision AS total_cost_usd,
                    COALESCE(AVG(duration_ms), 0)::double precision AS avg_duration_ms
                FROM agent_executions
                GROUP BY agent_id
                ORDER BY agent_id ASC
                """
            ).fetchall()

        return {
            "workflows_total": int(wf_row.get("total", 0)),
            "workflows_completed": int(wf_row.get("completed", 0)),
            "workflows_failed": int(wf_row.get("failed", 0)),
            "workflows_active": int(wf_row.get("active", 0)),
            "total_executions": int(ex_row.get("total_executions", 0)),
            "total_input_tokens": int(ex_row.get("input_tokens", 0)),
            "total_output_tokens": int(ex_row.get("output_tokens", 0)),
            "total_tokens": int(ex_row.get("total_tokens", 0)),
            "total_cost_usd": round(float(ex_row.get("total_cost_usd", 0.0)), 6),
            "tool_calls_ok": int(tool_row.get("ok_count", 0)),
            "tool_calls_denied": int(tool_row.get("denied_count", 0)),
            "tool_calls_error": int(tool_row.get("error_count", 0)),
            "by_agent": [
                {
                    "agent_id": r["agent_id"],
                    "executions": int(r["executions"]),
                    "succeeded": int(r["succeeded"]),
                    "failed": int(r["failed"]),
                    "total_tokens": int(r["total_tokens"]),
                    "total_cost_usd": round(float(r["total_cost_usd"]), 6),
                    "avg_duration_ms": round(float(r["avg_duration_ms"]), 2),
                }
                for r in by_agent_rows
            ],
        }

    @staticmethod
    def _to_workflow(row: dict[str, Any]) -> WorkflowSummary:
        return WorkflowSummary(
            id=str(row["id"]),
            title=row["title"],
            task_description=row["task_description"],
            mode=row["mode"],
            state=WorkflowState(row["state"]),
            selected_skills=list(row["selected_skills"]),
            file_ownership=dict(row["file_ownership"]),
            budget_usd=float(row["budget_usd"]),
            spent_usd=float(row["spent_usd"]),
            step_count=int(row["step_count"]),
            revision_count=int(row["revision_count"]),
            last_error=row["last_error"],
            created_at=row["created_at"],
            updated_at=row["updated_at"],
        )

    @staticmethod
    def _to_checkpoint(row: dict[str, Any]) -> CheckpointView:
        return CheckpointView(
            id=str(row["id"]),
            workflow_id=str(row["workflow_id"]),
            idempotency_key=row["idempotency_key"],
            from_state=row["from_state"],
            to_state=row["to_state"],
            step_name=row["step_name"],
            payload=dict(row["payload"]),
            created_at=row["created_at"],
        )

    @staticmethod
    def _to_artifact(row: dict[str, Any]) -> ArtifactView:
        return ArtifactView(
            id=str(row["id"]),
            workflow_id=str(row["workflow_id"]),
            artifact_type=row["artifact_type"],
            title=row["title"],
            sha256=row["sha256"],
            byte_size=int(row["byte_size"]),
            summary=row["summary"],
            storage_path=row["storage_path"],
            created_at=row["created_at"],
        )

    @staticmethod
    def _to_approval(row: dict[str, Any]) -> ApprovalRequestView:
        return ApprovalRequestView(
            id=str(row["id"]),
            workflow_id=str(row["workflow_id"]),
            gate=ApprovalGate(row["gate"]),
            status=ApprovalStatus(row["status"]),
            requested_by_agent=row["requested_by_agent"],
            artifact_id=str(row["artifact_id"]) if row["artifact_id"] else None,
            summary=row["summary"],
            decided_by=row["decided_by"],
            decision_comment=row["decision_comment"],
            created_at=row["created_at"],
            decided_at=row["decided_at"],
        )
