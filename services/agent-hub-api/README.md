# CloudForge Agent Hub API & Workflow Runtime (`AI-04` + `AI-05`)

Control plane and explicit checkpointed multi-agent workflow runtime built with **Python 3.12**, **FastAPI**, **Pydantic v2**, and isolated PostgreSQL persistence (`agent_hub_db`).

## Boundaries
- Completely decoupled from ClubHub's 6 Go microservices and 5 domain PostgreSQL databases.
- Supports both `multi_agent` (`architect-agent`, `backend-agent`, `frontend-agent`, `qa-security-reviewer`) and `single_agent` baseline execution modes.
- Vendor-neutral `ModelProvider` interface supporting **Google Gemini API** (`GEMINI_API_KEY`) and deterministic **`MockModelProvider`** for CI.

## Environment Variables
- `AGENT_HUB_PROVIDER`: `"mock"` (default) or `"gemini"`
- `GEMINI_API_KEY`: Required when `AGENT_HUB_PROVIDER=gemini`
- `GEMINI_MODEL`: Default `"gemini-2.5-flash"`
- `AGENT_HUB_PG_HOST` (`localhost`), `AGENT_HUB_PG_PORT` (`5433`), `AGENT_HUB_PG_USER` (`clubhub`), `AGENT_HUB_PG_PASSWORD` (`change_me_local_only`), `AGENT_HUB_PG_DB` (`agent_hub_db`)
- `AGENT_HUB_ARTIFACTS_DIR`: Defaults to `services/agent-hub-api/artifacts_data`

## Run & Test

```bash
python -m venv .venv
.venv/Scripts/python.exe -m pip install -e ".[dev]"
.venv/Scripts/python.exe -m pytest -v
.venv/Scripts/uvicorn app.main:app --port 8090 --reload
```
