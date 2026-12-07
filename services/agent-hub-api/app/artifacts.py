"""Artifact persistence using reference-by-ID storage (Local FS in dev -> S3 in AI-08)."""

from __future__ import annotations

import hashlib
import uuid
from datetime import datetime, timezone
from pathlib import Path

from .db import AgentHubRepository
from .models import ArtifactView
from .security import redact_secrets


class ArtifactStore:
    """Stores redacted execution artifacts by ID and records SHA-256 metadata in agent_hub_db."""

    def __init__(self, artifacts_root: Path, repo: AgentHubRepository) -> None:
        self.root = artifacts_root.resolve()
        self.repo = repo
        self.root.mkdir(parents=True, exist_ok=True)

    def save_text_artifact(
        self,
        *,
        workflow_id: str,
        artifact_type: str,
        title: str,
        content: str,
        summary: str,
        extension: str = "json",
    ) -> ArtifactView:
        artifact_id = str(uuid.uuid4())
        redacted = redact_secrets(content)
        raw_bytes = redacted.encode("utf-8")
        digest = hashlib.sha256(raw_bytes).hexdigest()

        wf_dir = self.root / workflow_id
        wf_dir.mkdir(parents=True, exist_ok=True)
        rel_path = f"{workflow_id}/{artifact_id}.{extension}"
        target = self.root / rel_path
        target.write_bytes(raw_bytes)

        artifact = ArtifactView(
            id=artifact_id,
            workflow_id=workflow_id,
            artifact_type=artifact_type,
            title=title,
            sha256=digest,
            byte_size=len(raw_bytes),
            summary=redact_secrets(summary)[:400],
            storage_path=rel_path,
            created_at=datetime.now(timezone.utc),
        )
        return self.repo.insert_artifact(artifact)

    def read_artifact_content(self, artifact_id: str) -> tuple[ArtifactView, str] | None:
        meta = self.repo.get_artifact(artifact_id)
        if meta is None:
            return None
        target = (self.root / meta.storage_path).resolve()
        if not target.is_file():
            return None
        return meta, target.read_text(encoding="utf-8")
