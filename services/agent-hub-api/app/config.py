"""Runtime configuration for CloudForge Agent Hub API."""

from __future__ import annotations

import os
from dataclasses import dataclass
from pathlib import Path


@dataclass(frozen=True)
class AgentHubConfig:
    provider: str = "mock"
    gemini_api_key: str = ""
    gemini_model: str = "gemini-2.5-flash"
    pg_host: str = "localhost"
    pg_port: int = 5433
    pg_user: str = "clubhub"
    pg_password: str = "change_me_local_only"
    pg_db: str = "agent_hub_db"
    repo_root: Path = Path(__file__).resolve().parents[3]
    artifacts_dir: Path = Path(__file__).resolve().parents[1] / "artifacts_data"
    max_steps: int = 12
    max_retries_per_step: int = 2
    max_revisions: int = 2
    step_timeout_s: float = 90.0
    default_budget_usd: float = 0.50

    @classmethod
    def from_env(cls) -> "AgentHubConfig":
        service_root = Path(__file__).resolve().parents[1]
        default_repo = Path(__file__).resolve().parents[3]
        repo_env = os.environ.get("AGENT_HUB_REPO_ROOT", "").strip()
        artifacts_env = os.environ.get("AGENT_HUB_ARTIFACTS_DIR", "").strip()
        return cls(
            provider=os.environ.get("AGENT_HUB_PROVIDER", "mock").strip().lower() or "mock",
            gemini_api_key=os.environ.get("GEMINI_API_KEY", "").strip(),
            gemini_model=os.environ.get("GEMINI_MODEL", "gemini-2.5-flash").strip() or "gemini-2.5-flash",
            pg_host=os.environ.get("AGENT_HUB_PG_HOST", "localhost").strip() or "localhost",
            pg_port=int(os.environ.get("AGENT_HUB_PG_PORT", "5433")),
            pg_user=os.environ.get("AGENT_HUB_PG_USER", "clubhub").strip() or "clubhub",
            pg_password=os.environ.get("AGENT_HUB_PG_PASSWORD", "change_me_local_only"),
            pg_db=os.environ.get("AGENT_HUB_PG_DB", "agent_hub_db").strip() or "agent_hub_db",
            repo_root=Path(repo_env) if repo_env else default_repo,
            artifacts_dir=Path(artifacts_env) if artifacts_env else (service_root / "artifacts_data"),
            max_steps=int(os.environ.get("AGENT_HUB_MAX_STEPS", "12")),
            max_retries_per_step=int(os.environ.get("AGENT_HUB_MAX_RETRIES", "2")),
            max_revisions=int(os.environ.get("AGENT_HUB_MAX_REVISIONS", "2")),
            step_timeout_s=float(os.environ.get("AGENT_HUB_STEP_TIMEOUT_S", "90.0")),
            default_budget_usd=float(os.environ.get("AGENT_HUB_DEFAULT_BUDGET_USD", "0.50")),
        )
