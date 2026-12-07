"""Vendor-neutral ModelProvider Protocol, standardized request/response types, and error hierarchy."""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any, Protocol


class ProviderError(Exception):
    """Base normalized exception across all LLM providers."""


class ProviderAuthError(ProviderError):
    """Raised when provider API credentials are missing, expired, or rejected (401/403)."""


class ProviderRateLimitError(ProviderError):
    """Raised when provider rate limits (429) persist past retry budget."""


class ProviderTimeoutError(ProviderError):
    """Raised when provider HTTP invocation exceeds step timeout."""


class ProviderSchemaError(ProviderError):
    """Raised when provider output fails structured JSON parsing or schema expectations."""


@dataclass(frozen=True)
class TokenUsage:
    input_tokens: int
    output_tokens: int

    @property
    def total_tokens(self) -> int:
        return self.input_tokens + self.output_tokens


@dataclass(frozen=True)
class ModelRequest:
    agent_id: str
    step_name: str
    system_prompt: str
    user_prompt: str
    model_id: str = "gemini-2.5-flash"
    temperature: float = 0.2
    max_output_tokens: int = 2048
    timeout_s: float = 45.0
    metadata: dict[str, Any] = field(default_factory=dict)


@dataclass(frozen=True)
class ModelResponse:
    provider_name: str
    model_id: str
    structured_output: dict[str, Any]
    raw_text: str
    usage: TokenUsage
    estimated_cost_usd: float
    duration_ms: int


class ModelProvider(Protocol):
    provider_name: str

    async def generate_structured(self, request: ModelRequest) -> ModelResponse:
        """Invoke LLM and return validated JSON dictionary plus token/cost metadata."""
        ...
