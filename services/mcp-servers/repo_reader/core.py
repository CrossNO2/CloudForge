"""Core read-only repository and filesystem inspection logic with strict path confinement."""

from __future__ import annotations

import json
import os
import re
import subprocess
import time
from dataclasses import dataclass
from pathlib import Path

from common.audit import ToolAuditLogger
from common.security import frame_untrusted_output

BLOCKED_DIR_NAMES = frozenset({".git", "node_modules", ".venv", "venv", ".next", "__pycache__", ".pytest_cache"})
BLOCKED_EXTENSIONS = frozenset({".pem", ".key", ".crt", ".p12", ".pfx", ".jks"})
SENSITIVE_NAME_SUBSTRINGS = ("credentials", "secret", "id_rsa", "id_ed25519")


class RepoAccessError(ValueError):
    """Raised when a requested path or query violates repository access security rules."""


@dataclass(frozen=True)
class RepoReaderConfig:
    repo_root: Path
    max_file_bytes: int = 32_768
    max_results: int = 100
    git_timeout_s: float = 5.0


def _is_blocked_name(name: str) -> bool:
    lower = name.lower()
    if lower in BLOCKED_DIR_NAMES:
        return True
    if lower == ".env" or (lower.startswith(".env.") and lower != ".env.example"):
        return True
    suffix = Path(lower).suffix
    if suffix in BLOCKED_EXTENSIONS:
        return True
    if any(token in lower for token in SENSITIVE_NAME_SUBSTRINGS):
        return True
    return False


class RepoReaderService:
    """Controlled read-only repository accessor locked inside a single REPO_ROOT."""

    def __init__(self, config: RepoReaderConfig, audit: ToolAuditLogger | None = None) -> None:
        self.root = config.repo_root.resolve()
        self.config = config
        self.audit = audit or ToolAuditLogger("mcp-repo-reader")

    def resolve_safe_path(self, relative_path: str) -> Path:
        if not relative_path or "\x00" in relative_path:
            raise RepoAccessError("Path must be non-empty and free of null bytes.")

        raw = Path(relative_path)
        if raw.is_absolute():
            raise RepoAccessError("Absolute paths are rejected; supply a relative path within REPO_ROOT.")
        if ".." in raw.parts:
            raise RepoAccessError("Path traversal ('..') is forbidden.")

        candidate = self.root / raw
        try:
            resolved = candidate.resolve(strict=False)
        except OSError as exc:
            raise RepoAccessError(f"Unable to resolve path safely: {exc}") from exc

        try:
            rel_resolved = resolved.relative_to(self.root)
        except ValueError as exc:
            raise RepoAccessError("Resolved path escapes REPO_ROOT (symlink or boundary violation).") from exc

        for part in rel_resolved.parts:
            if _is_blocked_name(part):
                raise RepoAccessError(f"Access denied to protected path segment '{part}'.")

        return resolved

    def _run_audited(self, tool: str, args: dict[str, object], fn) -> str:
        t0 = time.perf_counter()
        try:
            raw_result = fn()
            framed = frame_untrusted_output(tool, raw_result, max_bytes=self.config.max_file_bytes)
            self.audit.record(
                tool=tool,
                status="OK",
                latency_ms=(time.perf_counter() - t0) * 1000.0,
                args=args,
            )
            return framed
        except Exception as exc:
            self.audit.record(
                tool=tool,
                status="DENIED" if isinstance(exc, RepoAccessError) else "ERROR",
                latency_ms=(time.perf_counter() - t0) * 1000.0,
                args=args,
                error=str(exc),
            )
            raise

    def list_files(self, relative_dir: str = ".", max_depth: int = 3) -> str:
        args = {"relative_dir": relative_dir, "max_depth": max_depth}

        def _exec() -> str:
            if max_depth < 1 or max_depth > 5:
                raise RepoAccessError("max_depth must be between 1 and 5.")
            target = self.resolve_safe_path(relative_dir)
            if not target.is_dir():
                raise RepoAccessError(f"Directory not found: {relative_dir}")

            collected: list[str] = []
            base_depth = len(target.parts)

            for current_root, dirs, files in os.walk(target, followlinks=False):
                cur_path = Path(current_root)
                rel_depth = len(cur_path.parts) - base_depth
                dirs[:] = sorted(d for d in dirs if not _is_blocked_name(d) and not (cur_path / d).is_symlink())
                if rel_depth >= max_depth:
                    dirs[:] = []

                for fname in sorted(files):
                    if _is_blocked_name(fname):
                        continue
                    fpath = cur_path / fname
                    if fpath.is_symlink():
                        try:
                            fpath.resolve().relative_to(self.root)
                        except ValueError:
                            continue
                    collected.append(fpath.relative_to(self.root).as_posix())
                    if len(collected) >= self.config.max_results:
                        return json.dumps({"files": collected, "truncated_list": True}, indent=2)

            return json.dumps({"files": collected, "truncated_list": False}, indent=2)

        return self._run_audited("list_files", args, _exec)

    def read_file_range(self, relative_path: str, start_line: int = 1, end_line: int = 200) -> str:
        args = {"relative_path": relative_path, "start_line": start_line, "end_line": end_line}

        def _exec() -> str:
            if start_line < 1 or end_line < start_line:
                raise RepoAccessError("Invalid line range: require 1 <= start_line <= end_line.")
            if end_line - start_line > 400:
                raise RepoAccessError("Line range exceeds maximum span of 400 lines.")

            target = self.resolve_safe_path(relative_path)
            if not target.is_file():
                raise RepoAccessError(f"File not found: {relative_path}")

            lines = target.read_text(encoding="utf-8", errors="replace").splitlines()
            slice_lines = lines[start_line - 1 : end_line]
            numbered = [f"{start_line + idx}: {line}" for idx, line in enumerate(slice_lines)]
            header = f"FILE: {target.relative_to(self.root).as_posix()} (lines {start_line}-{min(end_line, len(lines))} of {len(lines)})"
            return header + "\n" + "\n".join(numbered)

        return self._run_audited("read_file_range", args, _exec)

    def search_code(self, query: str, relative_dir: str = ".", max_matches: int = 50) -> str:
        args = {"query": query, "relative_dir": relative_dir, "max_matches": max_matches}

        def _exec() -> str:
            if not query or len(query) > 200:
                raise RepoAccessError("query must be between 1 and 200 characters.")
            if max_matches < 1 or max_matches > 100:
                raise RepoAccessError("max_matches must be between 1 and 100.")

            target_dir = self.resolve_safe_path(relative_dir)
            if not target_dir.is_dir():
                raise RepoAccessError(f"Directory not found: {relative_dir}")

            try:
                pattern = re.compile(query)
            except re.error:
                pattern = re.compile(re.escape(query))

            matches: list[dict[str, object]] = []
            for current_root, dirs, files in os.walk(target_dir, followlinks=False):
                cur_path = Path(current_root)
                dirs[:] = sorted(d for d in dirs if not _is_blocked_name(d) and not (cur_path / d).is_symlink())
                for fname in sorted(files):
                    if _is_blocked_name(fname):
                        continue
                    fpath = cur_path / fname
                    if fpath.is_symlink():
                        continue
                    try:
                        if fpath.stat().st_size > 512_000:
                            continue
                        content = fpath.read_text(encoding="utf-8")
                    except (OSError, UnicodeDecodeError):
                        continue

                    rel = fpath.relative_to(self.root).as_posix()
                    for line_no, text in enumerate(content.splitlines(), start=1):
                        if pattern.search(text):
                            matches.append({"file": rel, "line": line_no, "text": text[:240]})
                            if len(matches) >= max_matches:
                                return json.dumps({"matches": matches, "truncated": True}, indent=2)

            return json.dumps({"matches": matches, "truncated": False}, indent=2)

        return self._run_audited("search_code", args, _exec)

    def git_status_diff(self, include_diff: bool = False) -> str:
        args = {"include_diff": include_diff}

        def _exec() -> str:
            status_proc = subprocess.run(
                ["git", "status", "--short", "--branch"],
                cwd=self.root,
                capture_output=True,
                text=True,
                timeout=self.config.git_timeout_s,
                shell=False,
                check=False,
            )
            sections = ["=== git status ===", status_proc.stdout.strip() or status_proc.stderr.strip()]
            if include_diff:
                diff_proc = subprocess.run(
                    ["git", "diff", "--stat"],
                    cwd=self.root,
                    capture_output=True,
                    text=True,
                    timeout=self.config.git_timeout_s,
                    shell=False,
                    check=False,
                )
                sections.extend(["", "=== git diff --stat ===", diff_proc.stdout.strip() or "(clean)"])
            return "\n".join(sections)

        return self._run_audited("git_status_diff", args, _exec)
