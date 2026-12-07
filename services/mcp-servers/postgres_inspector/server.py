"""Official MCP SDK stdio server exposing controlled read-only PostgreSQL inspection tools."""

from __future__ import annotations

from mcp.server.mcpserver import MCPServer

from .core import PostgresInspectorConfig, PostgresInspectorService

service = PostgresInspectorService(PostgresInspectorConfig.from_env())
mcp = MCPServer("cloudforge-mcp-postgres-inspector")


@mcp.tool()
def list_tables(database: str, schema: str = "public") -> str:
    """List tables in an allowlisted development PostgreSQL database (read-only)."""
    return service.list_tables(database=database, schema=schema)


@mcp.tool()
def describe_table(database: str, table_name: str, schema: str = "public") -> str:
    """Inspect column definitions and indexes for a table in an allowlisted database."""
    return service.describe_table(database=database, table_name=table_name, schema=schema)


@mcp.tool()
def get_migration_versions(database: str) -> str:
    """Read golang-migrate schema_migrations version and dirty state."""
    return service.get_migration_versions(database=database)


@mcp.tool()
def explain_select_query(database: str, select_sql: str) -> str:
    """Run read-only EXPLAIN (FORMAT JSON) on a validated single SELECT/WITH query."""
    return service.explain_select_query(database=database, select_sql=select_sql)


if __name__ == "__main__":
    mcp.run(transport="stdio")
