# CloudForge Controlled Read-Only MCP Servers (`AI-03`)

Controlled Model Context Protocol (MCP) integrations for the CloudForge Hybrid AI Agent Hub, implemented with the official Python `mcp` SDK (`FastMCP` over `stdio` transport) per [ADR-0008](../../docs/adr/0008-mcp-security-and-orchestration-governance.md) and [SECURITY_GOVERNANCE.md](../../docs/ai/SECURITY_GOVERNANCE.md).

## Servers Included
1. **`repo_reader` (`python -m repo_reader.server`)**:
   - Read-only tools: `list_files`, `read_file_range`, `search_code`, `git_status_diff`.
   - Read-only resource: `repo://readme`.
   - Enforces canonical `REPO_ROOT` path confinement, rejects path traversal (`..`) and symlinks escaping root, blocks `.env*` (except `.env.example`), `*.pem`, `*.key`, `*secret*`, `*credentials*`, `.git`, `node_modules`, `.venv`, and frames all outputs inside `<untrusted_tool_output>`.
2. **`postgres_inspector` (`python -m postgres_inspector.server`)**:
   - Read-only tools: `list_tables`, `describe_table`, `get_migration_versions`, `explain_select_query`.
   - Enforces database allowlist (`identity_db`, `member_db`, `organization_db`, `event_db`, `attendance_db`, `agent_hub_db`), rejects comments/multi-statement/DDL/DML SQL keywords in Python, AND sets server-enforced PostgreSQL session options `default_transaction_read_only=on` + `statement_timeout=3000`.

> **Critical Transport Rule**: Over `stdio` transport, `stdout` carries MCP JSON-RPC frames exclusively. All structured audit logs are emitted to `stderr` (and optional `MCP_AUDIT_LOG_PATH`).

## Environment Variables
- `MCP_REPO_ROOT`: Absolute repository root (defaults to auto-detected CloudForge root).
- `MCP_PG_HOST` (`localhost`), `MCP_PG_PORT` (`5433`), `MCP_PG_USER` (`clubhub`), `MCP_PG_PASSWORD` (`change_me_local_only`).
- `MCP_AUDIT_LOG_PATH` *(optional)*: File path to append JSONL tool audit records.

## Local Setup & Verification

```bash
python -m venv .venv
.venv/Scripts/python.exe -m pip install -e ".[dev]"
.venv/Scripts/python.exe -m pytest -v
```
