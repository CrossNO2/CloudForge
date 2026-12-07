"""Structured JSON audit logger emitting exclusively to stderr (and optional JSONL file)."""

from __future__ import annotations

import json
import os
import sys
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from .security import redact_secrets


def _sanitize_value(value: Any) -> Any:
    if isinstance(value, str):
        redacted = redact_secrets(value)
        return redacted[:500] if len(redacted) > 500 else redacted
    if isinstance(value, dict):
        return {str(k): _sanitize_value(v) for k, v in value.items()}
    if isinstance(value, (list, tuple)):
        return [_sanitize_value(v) for v in value[:20]]
    return value


class ToolAuditLogger:
    """Emits structured audit records to stderr so MCP stdio stdout frames are never corrupted."""

    def __init__(self, server_name: str, log_path: Path | None = None) -> None:
        self.server_name = server_name
        env_path = os.environ.get("MCP_AUDIT_LOG_PATH", "").strip()
        self.log_path = log_path or (Path(env_path) if env_path else None)

    def record(
        self,
        *,
        tool: str,
        status: str,
        latency_ms: float,
        args: dict[str, Any],
        error: str | None = None,
    ) -> dict[str, Any]:
        entry: dict[str, Any] = {
            "timestamp": datetime.now(timezone.utc).isoformat(),
            "server": self.server_name,
            "tool": tool,
            "status": status,
            "latency_ms": round(latency_ms, 2),
            "sanitized_args": _sanitize_value(args),
        }
        if error:
            entry["error"] = redact_secrets(error)

        line = json.dumps(entry, ensure_ascii=False)
        print(line, file=sys.stderr, flush=True)

        if self.log_path is not None:
            self.log_path.parent.mkdir(parents=True, exist_ok=True)
            with self.log_path.open("a", encoding="utf-8") as fh:
                fh.write(line + "\n")

        return entry
