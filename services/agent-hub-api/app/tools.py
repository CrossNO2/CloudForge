"""Policy-checked ToolExecutor enforcing per-agent allowlists and DB tool_audit_logs."""

from __future__ import annotations

import json
import os
import re
import time
from pathlib import Path
from typing import Any

import psycopg

from .config import AgentHubConfig
from .db import AgentHubRepository
from .models import AgentSpec
from .security import frame_untrusted_data, redact_secrets

BLOCKED_SEGMENTS = frozenset({".git", "node_modules", ".venv", "venv", ".next", "__pycache__", ".pytest_cache"})
BLOCKED_EXTENSIONS = frozenset({".pem", ".key", ".crt", ".p12", ".pfx", ".jks"})
SENSITIVE_SUBSTRINGS = ("credentials", "secret", "id_rsa", "id_ed25519")


class ToolPermissionError(PermissionError):
    """Raised when an agent invokes a tool outside its allowlist or violates security confinement."""


class ToolExecutor:
    """Default-deny tool execution layer connecting runtime steps to read-only repo/DB tools."""

    def __init__(self, config: AgentHubConfig, repo: AgentHubRepository) -> None:
        self.config = config
        self.repo = repo
        self.root = config.repo_root.resolve()

    def execute_tool(
        self,
        *,
        workflow_id: str | None,
        execution_id: str | None,
        agent: AgentSpec,
        tool_name: str,
        args: dict[str, Any],
    ) -> str:
        t0 = time.perf_counter()
        if tool_name not in agent.allowed_tools:
            err_msg = f"Agent '{agent.agent_id}' is not permitted to invoke tool '{tool_name}'."
            self.repo.record_tool_audit(
                workflow_id=workflow_id,
                execution_id=execution_id,
                agent_id=agent.agent_id,
                tool_name=tool_name,
                status="DENIED",
                latency_ms=(time.perf_counter() - t0) * 1000.0,
                sanitized_args=self._sanitize_args(args),
                error_message=err_msg,
            )
            raise ToolPermissionError(err_msg)

        try:
            raw_output = self._dispatch(tool_name, args)
            framed = frame_untrusted_data(f"tool:{tool_name}", raw_output)
            self.repo.record_tool_audit(
                workflow_id=workflow_id,
                execution_id=execution_id,
                agent_id=agent.agent_id,
                tool_name=tool_name,
                status="OK",
                latency_ms=(time.perf_counter() - t0) * 1000.0,
                sanitized_args=self._sanitize_args(args),
            )
            return framed
        except Exception as exc:
            self.repo.record_tool_audit(
                workflow_id=workflow_id,
                execution_id=execution_id,
                agent_id=agent.agent_id,
                tool_name=tool_name,
                status="ERROR",
                latency_ms=(time.perf_counter() - t0) * 1000.0,
                sanitized_args=self._sanitize_args(args),
                error_message=str(exc),
            )
            raise

    @staticmethod
    def _sanitize_args(args: dict[str, Any]) -> dict[str, Any]:
        return {str(k): redact_secrets(str(v))[:200] for k, v in args.items()}

    def _resolve_safe_path(self, rel_path: str) -> Path:
        if not rel_path or "\x00" in rel_path:
            raise ToolPermissionError("Path must be non-empty and free of null bytes.")
        p = Path(rel_path)
        if p.is_absolute() or ".." in p.parts:
            raise ToolPermissionError("Absolute or traversing path rejected.")
        resolved = (self.root / p).resolve(strict=False)
        rel = resolved.relative_to(self.root)
        for seg in rel.parts:
            low = seg.lower()
            if low in BLOCKED_SEGMENTS:
                raise ToolPermissionError(f"Blocked segment: {seg}")
            if low == ".env" or (low.startswith(".env.") and low != ".env.example"):
                raise ToolPermissionError(f"Blocked secret env file: {seg}")
            if Path(low).suffix in BLOCKED_EXTENSIONS or any(s in low for s in SENSITIVE_SUBSTRINGS):
                raise ToolPermissionError(f"Blocked sensitive file: {seg}")
        return resolved

    def _dispatch(self, tool_name: str, args: dict[str, Any]) -> str:
        if tool_name == "list_files":
            rel_dir = str(args.get("relative_dir", "."))
            max_depth = min(4, max(1, int(args.get("max_depth", 2))))
            target = self._resolve_safe_path(rel_dir)
            files: list[str] = []
            base_depth = len(target.parts)
            for root_dir, dirs, fnames in os.walk(target, followlinks=False):
                cur = Path(root_dir)
                dirs[:] = sorted(d for d in dirs if d.lower() not in BLOCKED_SEGMENTS)
                if len(cur.parts) - base_depth >= max_depth:
                    dirs[:] = []
                for fn in sorted(fnames):
                    low = fn.lower()
                    if low == ".env" or (low.startswith(".env.") and low != ".env.example"):
                        continue
                    if Path(low).suffix in BLOCKED_EXTENSIONS:
                        continue
                    files.append((cur / fn).relative_to(self.root).as_posix())
                    if len(files) >= 60:
                        return json.dumps({"files": files, "truncated": True}, indent=2)
            return json.dumps({"files": files, "truncated": False}, indent=2)

        if tool_name == "read_file_range":
            rel_path = str(args.get("relative_path", "README.md"))
            start_line = max(1, int(args.get("start_line", 1)))
            end_line = min(start_line + 199, int(args.get("end_line", start_line + 80)))
            target = self._resolve_safe_path(rel_path)
            lines = target.read_text(encoding="utf-8", errors="replace").splitlines()
            snippet = [f"{start_line + idx}: {line}" for idx, line in enumerate(lines[start_line - 1 : end_line])]
            return "\n".join(snippet)

        if tool_name == "list_tables":
            db_name = str(args.get("database", "member_db"))
            allowed_dbs = {"identity_db", "member_db", "organization_db", "event_db", "attendance_db", "agent_hub_db"}
            if db_name not in allowed_dbs:
                raise ToolPermissionError(f"Database '{db_name}' outside allowlist.")
            with psycopg.connect(
                host=self.config.pg_host,
                port=self.config.pg_port,
                dbname=db_name,
                user=self.config.pg_user,
                password=self.config.pg_password,
                connect_timeout=5,
                options="-c default_transaction_read_only=on -c statement_timeout=3000",
                autocommit=True,
            ) as conn:
                rows = conn.execute(
                    "SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' ORDER BY table_name"
                ).fetchall()
            return json.dumps({"database": db_name, "tables": [r[0] for r in rows]}, indent=2)

        if tool_name == "get_migration_versions":
            db_name = str(args.get("database", "member_db"))
            if db_name not in {"identity_db", "member_db", "organization_db", "event_db", "attendance_db"}:
                raise ToolPermissionError(f"Database '{db_name}' outside ClubHub migration allowlist.")
            with psycopg.connect(
                host=self.config.pg_host,
                port=self.config.pg_port,
                dbname=db_name,
                user=self.config.pg_user,
                password=self.config.pg_password,
                connect_timeout=5,
                options="-c default_transaction_read_only=on -c statement_timeout=3000",
                autocommit=True,
            ) as conn:
                rows = conn.execute("SELECT version, dirty FROM public.schema_migrations").fetchall()
            return json.dumps(
                {"database": db_name, "versions": [{"version": int(r[0]), "dirty": bool(r[1])} for r in rows]},
                indent=2,
            )

        if tool_name == "search_code":
            query = str(args.get("query", ""))[:120]
            rel_dir = str(args.get("relative_dir", "docs"))
            target = self._resolve_safe_path(rel_dir)
            pat = re.compile(re.escape(query))
            hits: list[dict[str, object]] = []
            for root_dir, dirs, fnames in os.walk(target, followlinks=False):
                dirs[:] = sorted(d for d in dirs if d.lower() not in BLOCKED_SEGMENTS)
                for fn in sorted(fnames):
                    fpath = Path(root_dir) / fn
                    try:
                        text = fpath.read_text(encoding="utf-8")
                    except (OSError, UnicodeDecodeError):
                        continue
                    for idx, line in enumerate(text.splitlines(), start=1):
                        if pat.search(line):
                            hits.append({"file": fpath.relative_to(self.root).as_posix(), "line": idx})
                            if len(hits) >= 20:
                                return json.dumps({"matches": hits, "truncated": True}, indent=2)
            return json.dumps({"matches": hits, "truncated": False}, indent=2)

        raise ToolPermissionError(f"Tool '{tool_name}' is not supported by ToolExecutor.")
