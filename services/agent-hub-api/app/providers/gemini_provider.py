"""Google Gemini API ModelProvider adapter using httpx with structured JSON output and bounded retries."""

from __future__ import annotations

import asyncio
import json
import time
from typing import Any

import httpx

from ..security import redact_secrets
from .base import (
    ModelRequest,
    ModelResponse,
    ProviderAuthError,
    ProviderError,
    ProviderRateLimitError,
    ProviderSchemaError,
    ProviderTimeoutError,
    TokenUsage,
)

GEMINI_API_BASE = "https://generativelanguage.googleapis.com/v1beta/models"


class GeminiModelProvider:
    provider_name = "gemini"

    def __init__(
        self,
        api_key: str,
        *,
        max_retries: int = 2,
        transport: httpx.AsyncBaseTransport | None = None,
    ) -> None:
        self.api_key = api_key.strip()
        self.max_retries = max_retries
        self.transport = transport

    @staticmethod
    def _estimate_cost(input_tokens: int, output_tokens: int) -> float:
        # Conservative baseline pricing approximation for flash-tier models (USD)
        return round((input_tokens * 0.00000015) + (output_tokens * 0.00000060), 6)

    async def generate_structured(self, request: ModelRequest) -> ModelResponse:
        if not self.api_key:
            raise ProviderAuthError("GEMINI_API_KEY is not configured.")

        url = f"{GEMINI_API_BASE}/{request.model_id}:generateContent"
        headers = {
            "Content-Type": "application/json",
            "x-goog-api-key": self.api_key,
        }
        payload: dict[str, Any] = {
            "systemInstruction": {"parts": [{"text": redact_secrets(request.system_prompt)}]},
            "contents": [{"role": "user", "parts": [{"text": redact_secrets(request.user_prompt)}]}],
            "generationConfig": {
                "temperature": request.temperature,
                "maxOutputTokens": request.max_output_tokens,
                "responseMimeType": "application/json",
            },
        }

        t0 = time.perf_counter()
        last_exc: Exception | None = None

        async with httpx.AsyncClient(timeout=request.timeout_s, transport=self.transport) as client:
            for attempt in range(self.max_retries + 1):
                try:
                    resp = await client.post(url, headers=headers, json=payload)
                except httpx.TimeoutException as exc:
                    raise ProviderTimeoutError(f"Gemini request timed out after {request.timeout_s}s") from exc
                except httpx.HTTPError as exc:
                    last_exc = exc
                    if attempt < self.max_retries:
                        await asyncio.sleep(0.2 * (2**attempt))
                        continue
                    raise ProviderError(f"Gemini transport error: {exc}") from exc

                if resp.status_code in (401, 403):
                    raise ProviderAuthError(f"Gemini authentication/authorization failed ({resp.status_code}).")

                if resp.status_code == 429 or resp.status_code >= 500:
                    if attempt < self.max_retries:
                        await asyncio.sleep(0.2 * (2**attempt))
                        continue
                    if resp.status_code == 429:
                        raise ProviderRateLimitError("Gemini API rate limit (429) persisted after retries.")
                    raise ProviderError(f"Gemini upstream server error ({resp.status_code}).")

                if resp.status_code >= 400:
                    raise ProviderError(f"Gemini client request rejected ({resp.status_code}).")

                data = resp.json()
                candidates = data.get("candidates") or []
                if not candidates:
                    raise ProviderSchemaError("Gemini response contained zero candidates.")

                parts = candidates[0].get("content", {}).get("parts") or []
                raw_text = "".join(str(p.get("text", "")) for p in parts).strip()
                if not raw_text:
                    raise ProviderSchemaError("Gemini response candidate text was empty.")

                try:
                    structured = json.loads(raw_text)
                except json.JSONDecodeError as exc:
                    raise ProviderSchemaError(f"Gemini returned invalid JSON payload: {exc}") from exc

                if not isinstance(structured, dict):
                    raise ProviderSchemaError("Gemini JSON root must be a JSON object.")

                usage_meta = data.get("usageMetadata") or {}
                usage = TokenUsage(
                    input_tokens=int(usage_meta.get("promptTokenCount", 0)),
                    output_tokens=int(usage_meta.get("candidatesTokenCount", 0)),
                )
                duration_ms = max(1, int((time.perf_counter() - t0) * 1000))
                return ModelResponse(
                    provider_name=self.provider_name,
                    model_id=request.model_id,
                    structured_output=structured,
                    raw_text=raw_text,
                    usage=usage,
                    estimated_cost_usd=self._estimate_cost(usage.input_tokens, usage.output_tokens),
                    duration_ms=duration_ms,
                )

        raise ProviderError(f"Gemini request failed unexpectedly: {last_exc}")
