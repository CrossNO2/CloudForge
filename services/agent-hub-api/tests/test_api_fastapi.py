"""FastAPI HTTP integration tests for CloudForge Agent Hub Control Plane."""

from __future__ import annotations

import json
from pathlib import Path

from fastapi.testclient import TestClient

from app.config import AgentHubConfig
from app.main import create_app


def _make_client_config(tmp_path: Path) -> AgentHubConfig:
    return AgentHubConfig(
        provider="mock",
        pg_host="localhost",
        pg_port=5433,
        pg_user="clubhub",
        pg_password="change_me_local_only",
        pg_db="agent_hub_db",
        repo_root=Path(__file__).resolve().parents[3],
        artifacts_dir=tmp_path / "artifacts",
    )


def test_health_ready_and_registries_expose_no_secrets(tmp_path: Path) -> None:
    app = create_app(_make_client_config(tmp_path))
    with TestClient(app) as client:
        h = client.get("/healthz")
        assert h.status_code == 200
        assert h.json() == {"status": "ok", "service": "agent-hub-api"}

        r = client.get("/readyz")
        assert r.status_code == 200
        assert r.json()["status"] == "ready"
        assert r.json()["database"] == "agent_hub_db"

        agents = client.get("/api/v1/agents")
        assert agents.status_code == 200
        agent_ids = {a["agent_id"] for a in agents.json()}
        assert {"architect-agent", "backend-agent", "frontend-agent", "qa-security-reviewer"}.issubset(agent_ids)

        skills = client.get("/api/v1/skills")
        assert skills.status_code == 200
        skill_names = {s["name"] for s in skills.json()}
        assert {"go-backend-engineering", "nextjs-frontend-engineering", "database-engineering", "security-review"}.issubset(skill_names)

        mcps = client.get("/api/v1/mcp-servers")
        assert mcps.status_code == 200
        assert all(m["permission_mode"] == "READ_ONLY" for m in mcps.json())

        combined = json.dumps({"a": agents.json(), "s": skills.json(), "m": mcps.json()})
        assert "change_me_local_only" not in combined
        assert "postgres://" not in combined


def test_http_workflow_lifecycle_and_revision_loop(tmp_path: Path) -> None:
    app = create_app(_make_client_config(tmp_path))
    with TestClient(app) as client:
        created = client.post(
            "/api/v1/workflows",
            json={
                "title": "API Revision Loop Test",
                "task_description": "Implement event export route and frontend button via BFF",
                "mode": "multi_agent",
                "budget_usd": 0.50,
            },
        )
        assert created.status_code == 201
        wf_id = created.json()["id"]

        started = client.post(f"/api/v1/workflows/{wf_id}/start")
        assert started.status_code == 200
        assert started.json()["workflow"]["state"] == "AWAITING_PLAN_APPROVAL"

        pending_approvals = client.get(f"/api/v1/approvals?workflow_id={wf_id}&status=PENDING").json()
        assert len(pending_approvals) == 1
        plan_approval_id = pending_approvals[0]["id"]

        after_plan = client.post(
            f"/api/v1/approvals/{plan_approval_id}/decide",
            json={"decision": "APPROVED", "actor": "Cross", "comment": "Looks clean"},
        )
        assert after_plan.status_code == 200
        assert after_plan.json()["workflow"]["state"] == "AWAITING_ACCEPTANCE"

        # Request a revision at FINAL_ACCEPTANCE gate -> returns cleanly to AWAITING_PLAN_APPROVAL with revision_count=1
        pending_final = client.get(f"/api/v1/approvals?workflow_id={wf_id}&status=PENDING").json()
        assert len(pending_final) == 1
        final_id_1 = pending_final[0]["id"]

        revised = client.post(
            f"/api/v1/approvals/{final_id_1}/decide",
            json={"decision": "REVISION_REQUESTED", "actor": "Cross", "comment": "Refine test matrix"},
        )
        assert revised.status_code == 200
        assert revised.json()["workflow"]["revision_count"] == 1
        assert revised.json()["workflow"]["state"] == "AWAITING_PLAN_APPROVAL"

        # Inspect an artifact via GET /api/v1/artifacts/{id}
        first_artifact_id = revised.json()["artifacts"][0]["id"]
        art_resp = client.get(f"/api/v1/artifacts/{first_artifact_id}")
        assert art_resp.status_code == 200
        assert art_resp.json()["metadata"]["workflow_id"] == wf_id
        assert len(art_resp.json()["content"]) > 0
