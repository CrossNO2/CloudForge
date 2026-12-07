"""Official MCP SDK stdio server exposing controlled read-only repository tools."""

from __future__ import annotations

import os
from pathlib import Path

from mcp.server.mcpserver import MCPServer

from .core import RepoReaderConfig, RepoReaderService


def _default_repo_root() -> Path:
    env_root = os.environ.get("MCP_REPO_ROOT", "").strip()
    if env_root:
        return Path(env_root)
    return Path(__file__).resolve().parents[3]


service = RepoReaderService(RepoReaderConfig(repo_root=_default_repo_root()))
mcp = MCPServer("cloudforge-mcp-repo-reader")


@mcp.tool()
def list_files(relative_dir: str = ".", max_depth: int = 3) -> str:
    """List non-sensitive files inside REPO_ROOT up to max_depth (1..5)."""
    return service.list_files(relative_dir=relative_dir, max_depth=max_depth)


@mcp.tool()
def read_file_range(relative_path: str, start_line: int = 1, end_line: int = 200) -> str:
    """Read a line-bounded snippet (max 400 lines) from an allowlisted repository file."""
    return service.read_file_range(
        relative_path=relative_path,
        start_line=start_line,
        end_line=end_line,
    )


@mcp.tool()
def search_code(query: str, relative_dir: str = ".", max_matches: int = 50) -> str:
    """Search UTF-8 source files inside REPO_ROOT with regex/substring matching."""
    return service.search_code(query=query, relative_dir=relative_dir, max_matches=max_matches)


@mcp.tool()
def git_status_diff(include_diff: bool = False) -> str:
    """Inspect read-only git branch/working-tree status (and optional diff --stat)."""
    return service.git_status_diff(include_diff=include_diff)


@mcp.resource("repo://readme")
def read_project_readme() -> str:
    """Read the CloudForge repository README via the controlled read-only boundary."""
    return service.read_file_range("README.md", start_line=1, end_line=120)


if __name__ == "__main__":
    mcp.run(transport="stdio")
