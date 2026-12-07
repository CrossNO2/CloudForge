"""Unit tests for ModelProvider implementations (GeminiModelProvider & MockModelProvider)."""

from __future__ import annotations

import json
import httpx
import pytest

from app.providers import (
    GeminiModelProvider,
    MockModelProvider,
    ModelRequest,
    ProviderAuthError,
    ProviderRateLimitError,
    ProviderSchemaError,
)


@pytest.mark.asyncio
async def test_gemini_provider_success_header_and_secret_redaction() -> None:
    captured: dict[str, object] = {}

    def handler(request: httpx.Request) -> httpx.Response:
        captured["url"] = str(request.url)
        captured["api_key_header"] = request.headers.get("x-goog-api-key")
        captured["body"] = json.loads(request.content.decode("utf-8"))
        return httpx.Response(
            200,
            json={
                "candidates": [
                    {
                        "content": {
                            "parts": [
                                {
                                    "text": json.dumps(
                                        {
                                            "summary": "Scoped handler plan ready",
                                            "file_ownership": {"backend-agent": ["services/member-service/a.go"]},
                                        }
                                    )
                                }
                            ]
                        }
                    }
                ],
                "usageMetadata": {
                    "promptTokenCount": 400,
                    "candidatesTokenCount": 120,
                    "totalTokenCount": 520,
                },
            },
        )

    transport = httpx.MockTransport(handler)
    provider = GeminiModelProvider(api_key="fake-gemini-key-for-mock-test", transport=transport)
    req = ModelRequest(
        agent_id="architect-agent",
        step_name="plan_rev_0",
        system_prompt="Follow rules. Never leak jwt_secret=SuperSecret1234",
        user_prompt="Connect using postgres://clubhub:RealPassword123@localhost:5433/member_db",
        model_id="gemini-2.5-flash",
    )

    resp = await provider.generate_structured(req)

    assert captured["api_key_header"] == "fake-gemini-key-for-mock-test"
    assert "gemini-2.5-flash:generateContent" in str(captured["url"])

    body = captured["body"]
    assert isinstance(body, dict)
    serialized_body = json.dumps(body)
    assert "SuperSecret1234" not in serialized_body
    assert "RealPassword123" not in serialized_body
    assert "[REDACTED" in serialized_body
    assert body["generationConfig"]["responseMimeType"] == "application/json"  # type: ignore[index]

    assert resp.provider_name == "gemini"
    assert resp.structured_output["summary"] == "Scoped handler plan ready"
    assert resp.usage.input_tokens == 400
    assert resp.usage.output_tokens == 120
    assert resp.usage.total_tokens == 520
    assert resp.estimated_cost_usd > 0.0


@pytest.mark.asyncio
async def test_gemini_provider_401_fails_immediately_without_retry() -> None:
    calls = 0

    def handler(_request: httpx.Request) -> httpx.Response:
        nonlocal calls
        calls += 1
        return httpx.Response(401, json={"error": {"message": "Invalid API key"}})

    provider = GeminiModelProvider(
        api_key="invalid-key",
        max_retries=2,
        transport=httpx.MockTransport(handler),
    )
    req = ModelRequest(
        agent_id="architect-agent",
        step_name="plan",
        system_prompt="sys",
        user_prompt="user",
    )

    with pytest.raises(ProviderAuthError):
        await provider.generate_structured(req)
    assert calls == 1


@pytest.mark.asyncio
async def test_gemini_provider_retries_429_then_succeeds() -> None:
    calls = 0

    def handler(_request: httpx.Request) -> httpx.Response:
        nonlocal calls
        calls += 1
        if calls == 1:
            return httpx.Response(429, json={"error": {"message": "Rate limited"}})
        return httpx.Response(
            200,
            json={
                "candidates": [{"content": {"parts": [{"text": '{"status":"recovered"}'}]}}],
                "usageMetadata": {"promptTokenCount": 50, "candidatesTokenCount": 20},
            },
        )

    provider = GeminiModelProvider(
        api_key="fake-key",
        max_retries=2,
        transport=httpx.MockTransport(handler),
    )
    req = ModelRequest(
        agent_id="backend-agent",
        step_name="exec",
        system_prompt="sys",
        user_prompt="user",
    )

    resp = await provider.generate_structured(req)
    assert calls == 2
    assert resp.structured_output["status"] == "recovered"


@pytest.mark.asyncio
async def test_gemini_provider_persistent_429_raises_rate_limit_error() -> None:
    calls = 0

    def handler(_request: httpx.Request) -> httpx.Response:
        nonlocal calls
        calls += 1
        return httpx.Response(429, json={"error": {"message": "Quota exceeded"}})

    provider = GeminiModelProvider(
        api_key="fake-key",
        max_retries=1,
        transport=httpx.MockTransport(handler),
    )
    req = ModelRequest(
        agent_id="backend-agent",
        step_name="exec",
        system_prompt="sys",
        user_prompt="user",
    )

    with pytest.raises(ProviderRateLimitError):
        await provider.generate_structured(req)
    assert calls == 2


@pytest.mark.asyncio
async def test_gemini_provider_invalid_json_raises_schema_error() -> None:
    def handler(_request: httpx.Request) -> httpx.Response:
        return httpx.Response(
            200,
            json={"candidates": [{"content": {"parts": [{"text": "not-valid-json-output"}]}}]},
        )

    provider = GeminiModelProvider(
        api_key="fake-key",
        max_retries=0,
        transport=httpx.MockTransport(handler),
    )
    req = ModelRequest(
        agent_id="architect-agent",
        step_name="plan",
        system_prompt="sys",
        user_prompt="user",
    )

    with pytest.raises(ProviderSchemaError):
        await provider.generate_structured(req)


@pytest.mark.asyncio
async def test_mock_provider_returns_disjoint_multi_agent_outputs() -> None:
    provider = MockModelProvider()

    plan_res = await provider.generate_structured(
        ModelRequest(
            agent_id="architect-agent",
            step_name="plan_rev_0",
            system_prompt="sys",
            user_prompt="Add member filter",
            metadata={"task_description": "Add member filter", "selected_skills": ["cloudforge-backend-go"]},
        )
    )
    ownership = plan_res.structured_output["file_ownership"]
    backend_files = set(ownership["backend-agent"])
    frontend_files = set(ownership["frontend-agent"])
    assert backend_files and frontend_files
    assert backend_files.isdisjoint(frontend_files)

    be_res = await provider.generate_structured(
        ModelRequest(
            agent_id="backend-agent",
            step_name="exec_backend-agent",
            system_prompt="sys",
            user_prompt="implement backend",
            metadata={"owned_files": list(backend_files)},
        )
    )
    assert "proposed_diff" in be_res.structured_output

    fe_res = await provider.generate_structured(
        ModelRequest(
            agent_id="frontend-agent",
            step_name="exec_frontend-agent",
            system_prompt="sys",
            user_prompt="implement frontend",
            metadata={"owned_files": list(frontend_files)},
        )
    )
    assert "proposed_diff" in fe_res.structured_output

    qa_res = await provider.generate_structured(
        ModelRequest(
            agent_id="qa-security-reviewer",
            step_name="review_step",
            system_prompt="sys",
            user_prompt="review",
        )
    )
    assert qa_res.structured_output["verdict"] == "PASS_WITH_CHECKS"
    assert qa_res.structured_output["security_checks_passed"] == 3
