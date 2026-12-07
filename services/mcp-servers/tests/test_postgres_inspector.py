"""Negative SQL/DB boundary tests and live PostgreSQL read-only tests for mcp-postgres-inspector."""

from __future__ import annotations

import json

import psycopg
import pytest

from postgres_inspector.core import (
    PostgresInspectorConfig,
    PostgresInspectorService,
    SqlSecurityError,
    validate_database_name,
    validate_readonly_select_sql,
)


@pytest.mark.parametrize(
    "bad_sql",
    [
        "",
        "INSERT INTO members VALUES ('x')",
        "UPDATE members SET full_name = 'hacked'",
        "DELETE FROM members",
        "DROP TABLE members",
        "ALTER TABLE members ADD COLUMN x text",
        "TRUNCATE members",
        "COPY members TO '/tmp/out.csv'",
        "SELECT 1; DROP TABLE members",
        "SELECT * FROM members -- comment bypass",
        "SELECT /* block */ * FROM members",
        "SELECT * INTO leaked_table FROM members",
        "WITH d AS (DELETE FROM members RETURNING *) SELECT * FROM d",
    ],
)
def test_rejects_mutating_and_injection_sql(bad_sql: str) -> None:
    with pytest.raises(SqlSecurityError):
        validate_readonly_select_sql(bad_sql)


@pytest.mark.parametrize("bad_db", ["postgres", "template1", "member_db; DROP", "unknown_db"])
def test_rejects_non_allowlisted_databases(bad_db: str) -> None:
    with pytest.raises(SqlSecurityError):
        validate_database_name(bad_db)


def test_allows_clean_select_and_with_cte() -> None:
    assert validate_readonly_select_sql("SELECT id, full_name FROM members LIMIT 10;") == (
        "SELECT id, full_name FROM members LIMIT 10"
    )
    assert validate_readonly_select_sql("WITH top AS (SELECT id FROM members LIMIT 5) SELECT * FROM top")


def test_live_postgres_readonly_inspection_and_server_enforcement() -> None:
    svc = PostgresInspectorService(PostgresInspectorConfig.from_env())

    tables_out = svc.list_tables("member_db")
    assert '<untrusted_tool_output tool="list_tables"' in tables_out
    assert '"members"' in tables_out
    assert '"schema_migrations"' in tables_out

    desc_out = svc.describe_table("member_db", "members")
    assert '"member_code"' in desc_out
    assert '"club_id"' in desc_out

    mig_out = svc.get_migration_versions("member_db")
    inner_json = mig_out.split("\n", 1)[1].rsplit("\n", 1)[0]
    mig_payload = json.loads(inner_json)
    assert mig_payload["schema_migrations_present"] is True
    assert mig_payload["versions"][0]["version"] >= 2
    assert mig_payload["versions"][0]["dirty"] is False

    plan_out = svc.explain_select_query("member_db", "SELECT id, member_code FROM members LIMIT 5")
    assert '"explain_plan"' in plan_out

    # Verify PostgreSQL server itself blocks DDL/writes on the connection session
    with svc._connect("member_db") as conn:
        with pytest.raises(psycopg.errors.ReadOnlySqlTransaction):
            conn.execute("CREATE TABLE mcp_should_fail (id int)")
