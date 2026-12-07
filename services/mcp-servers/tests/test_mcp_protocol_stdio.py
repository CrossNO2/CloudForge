"""End-to-end tests spawning both real MCP servers via official mcp stdio_client."""

from __future__ import annotations

import sys
from pathlib import Path

from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client

MCP_ROOT = Path(__file__).resolve().parents[1]
REPO_ROOT = Path(__file__).resolve().parents[3]


async def test_mcp_repo_reader_over_real_stdio_transport() -> None:
    params = StdioServerParameters(
        command=sys.executable,
        args=["-m", "repo_reader.server"],
        cwd=str(MCP_ROOT),
        env={"MCP_REPO_ROOT": str(REPO_ROOT)},
    )
    async with stdio_client(params) as (read_stream, write_stream):
        async with ClientSession(read_stream, write_stream) as session:
            await session.initialize()

            tools_res = await session.list_tools()
            tool_names = {t.name for t in tools_res.tools}
            assert tool_names == {"list_files", "read_file_range", "search_code", "git_status_diff"}

            ok_res = await session.call_tool(
                "read_file_range",
                {"relative_path": "README.md", "start_line": 1, "end_line": 5},
            )
            assert not ok_res.is_error
            text = ok_res.content[0].text
            assert '<untrusted_tool_output tool="read_file_range"' in text
            assert "CloudForge" in text

            blocked_res = await session.call_tool(
                "read_file_range",
                {"relative_path": "../../.env", "start_line": 1, "end_line": 5},
            )
            assert blocked_res.is_error


async def test_mcp_postgres_inspector_over_real_stdio_transport() -> None:
    params = StdioServerParameters(
        command=sys.executable,
        args=["-m", "postgres_inspector.server"],
        cwd=str(MCP_ROOT),
    )
    async with stdio_client(params) as (read_stream, write_stream):
        async with ClientSession(read_stream, write_stream) as session:
            await session.initialize()

            tools_res = await session.list_tools()
            tool_names = {t.name for t in tools_res.tools}
            assert tool_names == {
                "list_tables",
                "describe_table",
                "get_migration_versions",
                "explain_select_query",
            }

            ok_res = await session.call_tool("get_migration_versions", {"database": "identity_db"})
            assert not ok_res.is_error
            assert '"identity_db"' in ok_res.content[0].text

            blocked_res = await session.call_tool(
                "explain_select_query",
                {"database": "identity_db", "select_sql": "DROP TABLE accounts"},
            )
            assert blocked_res.is_error
