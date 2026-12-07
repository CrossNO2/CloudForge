"""Read-only PostgreSQL schema, migration version, and query-plan inspector."""

from __future__ import annotations

import json
import os
import re
import time
from dataclasses import dataclass

import psycopg

from common.audit import ToolAuditLogger
from common.security import frame_untrusted_output

ALLOWED_DATABASES = frozenset(
    {
        "identity_db",
        "member_db",
        "organization_db",
        "event_db",
        "attendance_db",
        "agent_hub_db",
    }
)

IDENTIFIER_RE = re.compile(r"^[a-zA-Z_][a-zA-Z0-9_]{0,62}$")
FORBIDDEN_SQL_KEYWORDS_RE = re.compile(
    r"\b("
    r"INSERT|UPDATE|DELETE|DROP|ALTER|TRUNCATE|CREATE|GRANT|REVOKE|COPY|"
    r"DO|CALL|EXECUTE|SET|RESET|LOCK|VACUUM|ANALYZE|INTO|MERGE|DISCARD|"
    r"LISTEN|NOTIFY|PREPARE|DEALLOCATE|PG_READ_FILE|PG_LS_DIR|PG_TERMINATE_BACKEND|"
    r"PG_SLEEP|DBLINK"
    r")\b",
    re.IGNORECASE,
)


class SqlSecurityError(ValueError):
    """Raised when a database target, identifier, or SQL query fails read-only policy."""


def validate_database_name(db_name: str) -> str:
    cleaned = db_name.strip()
    if cleaned not in ALLOWED_DATABASES:
        raise SqlSecurityError(
            f"Database '{db_name}' is not in the read-only allowlist: {sorted(ALLOWED_DATABASES)}"
        )
    return cleaned


def validate_identifier(name: str, label: str = "identifier") -> str:
    cleaned = name.strip()
    if not IDENTIFIER_RE.match(cleaned):
        raise SqlSecurityError(f"Invalid SQL {label}: '{name}'")
    return cleaned


def validate_readonly_select_sql(sql: str) -> str:
    """Validate that sql is a single pure SELECT/WITH statement with zero DDL/DML side-effects."""
    if not sql or not sql.strip():
        raise SqlSecurityError("SQL query must not be empty.")
    cleaned = sql.strip()
    if len(cleaned) > 4000:
        raise SqlSecurityError("SQL query exceeds 4000 character limit.")

    if "--" in cleaned or "/*" in cleaned or "*/" in cleaned:
        raise SqlSecurityError("SQL comments (-- or /* */) are rejected.")

    if cleaned.endswith(";"):
        cleaned = cleaned[:-1].strip()
    if ";" in cleaned:
        raise SqlSecurityError("Multiple SQL statements (embedded ';') are forbidden.")

    upper = cleaned.upper()
    if not (upper.startswith("SELECT ") or upper.startswith("WITH ")):
        raise SqlSecurityError("Only single SELECT or WITH ... SELECT queries are permitted.")

    match = FORBIDDEN_SQL_KEYWORDS_RE.search(cleaned)
    if match:
        raise SqlSecurityError(f"Forbidden SQL keyword detected: '{match.group(1).upper()}'.")

    return cleaned


@dataclass(frozen=True)
class PostgresInspectorConfig:
    host: str = "localhost"
    port: int = 5433
    user: str = "clubhub"
    password: str = "change_me_local_only"
    statement_timeout_ms: int = 3000
    connect_timeout_s: int = 5
    max_output_bytes: int = 32_768

    @classmethod
    def from_env(cls) -> "PostgresInspectorConfig":
        return cls(
            host=os.environ.get("MCP_PG_HOST", "localhost").strip() or "localhost",
            port=int(os.environ.get("MCP_PG_PORT", "5433")),
            user=os.environ.get("MCP_PG_USER", "clubhub").strip() or "clubhub",
            password=os.environ.get("MCP_PG_PASSWORD", "change_me_local_only"),
            statement_timeout_ms=int(os.environ.get("MCP_PG_STATEMENT_TIMEOUT_MS", "3000")),
        )


class PostgresInspectorService:
    """Read-only inspector connecting strictly with server-enforced read_only sessions."""

    def __init__(self, config: PostgresInspectorConfig, audit: ToolAuditLogger | None = None) -> None:
        self.config = config
        self.audit = audit or ToolAuditLogger("mcp-postgres-inspector")

    def _connect(self, db_name: str) -> psycopg.Connection:
        validated_db = validate_database_name(db_name)
        options = (
            f"-c default_transaction_read_only=on "
            f"-c statement_timeout={self.config.statement_timeout_ms}"
        )
        return psycopg.connect(
            host=self.config.host,
            port=self.config.port,
            dbname=validated_db,
            user=self.config.user,
            password=self.config.password,
            connect_timeout=self.config.connect_timeout_s,
            options=options,
            autocommit=True,
        )

    def _run_audited(self, tool: str, args: dict[str, object], fn) -> str:
        t0 = time.perf_counter()
        try:
            raw_result = fn()
            framed = frame_untrusted_output(tool, raw_result, max_bytes=self.config.max_output_bytes)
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
                status="DENIED" if isinstance(exc, SqlSecurityError) else "ERROR",
                latency_ms=(time.perf_counter() - t0) * 1000.0,
                args=args,
                error=str(exc),
            )
            raise

    def list_tables(self, database: str, schema: str = "public") -> str:
        args = {"database": database, "schema": schema}

        def _exec() -> str:
            safe_schema = validate_identifier(schema, "schema")
            with self._connect(database) as conn:
                rows = conn.execute(
                    """
                    SELECT table_name, table_type
                    FROM information_schema.tables
                    WHERE table_schema = %s
                    ORDER BY table_name
                    """,
                    (safe_schema,),
                ).fetchall()
            return json.dumps(
                {
                    "database": database,
                    "schema": safe_schema,
                    "tables": [{"table_name": r[0], "table_type": r[1]} for r in rows],
                },
                indent=2,
            )

        return self._run_audited("list_tables", args, _exec)

    def describe_table(self, database: str, table_name: str, schema: str = "public") -> str:
        args = {"database": database, "table_name": table_name, "schema": schema}

        def _exec() -> str:
            safe_schema = validate_identifier(schema, "schema")
            safe_table = validate_identifier(table_name, "table_name")
            with self._connect(database) as conn:
                columns = conn.execute(
                    """
                    SELECT column_name, data_type, is_nullable, column_default
                    FROM information_schema.columns
                    WHERE table_schema = %s AND table_name = %s
                    ORDER BY ordinal_position
                    """,
                    (safe_schema, safe_table),
                ).fetchall()
                indexes = conn.execute(
                    """
                    SELECT indexname, indexdef
                    FROM pg_indexes
                    WHERE schemaname = %s AND tablename = %s
                    ORDER BY indexname
                    """,
                    (safe_schema, safe_table),
                ).fetchall()

            return json.dumps(
                {
                    "database": database,
                    "schema": safe_schema,
                    "table": safe_table,
                    "columns": [
                        {
                            "name": c[0],
                            "type": c[1],
                            "nullable": c[2] == "YES",
                            "default": c[3],
                        }
                        for c in columns
                    ],
                    "indexes": [{"name": i[0], "definition": i[1]} for i in indexes],
                },
                indent=2,
            )

        return self._run_audited("describe_table", args, _exec)

    def get_migration_versions(self, database: str) -> str:
        args = {"database": database}

        def _exec() -> str:
            with self._connect(database) as conn:
                exists = conn.execute(
                    "SELECT to_regclass('public.schema_migrations') IS NOT NULL"
                ).fetchone()
                if not exists or not exists[0]:
                    return json.dumps({"database": database, "schema_migrations_present": False}, indent=2)

                rows = conn.execute(
                    "SELECT version, dirty FROM public.schema_migrations ORDER BY version DESC"
                ).fetchall()
            return json.dumps(
                {
                    "database": database,
                    "schema_migrations_present": True,
                    "versions": [{"version": int(r[0]), "dirty": bool(r[1])} for r in rows],
                },
                indent=2,
            )

        return self._run_audited("get_migration_versions", args, _exec)

    def explain_select_query(self, database: str, select_sql: str) -> str:
        args = {"database": database, "select_sql": select_sql}

        def _exec() -> str:
            safe_sql = validate_readonly_select_sql(select_sql)
            with self._connect(database) as conn:
                row = conn.execute(f"EXPLAIN (FORMAT JSON) {safe_sql}").fetchone()
            plan = row[0] if row else None
            return json.dumps(
                {
                    "database": database,
                    "sql": safe_sql,
                    "explain_plan": plan,
                },
                indent=2,
            )

        return self._run_audited("explain_select_query", args, _exec)
