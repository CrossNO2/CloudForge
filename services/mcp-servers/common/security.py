"""Secret redaction and untrusted data boundary framing helpers."""

from __future__ import annotations

import hashlib
import re

JWT_RE = re.compile(r"\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b")
BEARER_RE = re.compile(r"(?i)(Bearer\s+)[A-Za-z0-9._~+/=-]{8,}")
DSN_PASSWORD_RE = re.compile(r"(?i)\b((?:postgres(?:ql)?|redis|rediss)://[^:\s/@]+:)([^@\s]+)(@)")
AWS_KEY_RE = re.compile(r"\bAKIA[0-9A-Z]{16}\b")
GEMINI_KEY_RE = re.compile(r"\bAIza[0-9A-Za-z_-]{20,}\b")
OPENAI_KEY_RE = re.compile(r"\bsk-[A-Za-z0-9_-]{20,}\b")
ASSIGNMENT_SECRET_RE = re.compile(
    r"(?i)(\b(?:password|passwd|api_key|apikey|jwt_secret|secret_key|secret|token)\s*[:=]\s*[\"']?)([^\s\"',;]{4,})"
)


def redact_secrets(text: str) -> str:
    """Mask JWTs, Bearer tokens, DB DSN passwords, and API keys before output or logging."""
    if not text:
        return text
    out = JWT_RE.sub("[REDACTED_JWT]", text)
    out = BEARER_RE.sub(r"\1[REDACTED_TOKEN]", out)
    out = DSN_PASSWORD_RE.sub(r"\1[REDACTED_PASSWORD]\3", out)
    out = AWS_KEY_RE.sub("[REDACTED_AWS_KEY]", out)
    out = GEMINI_KEY_RE.sub("[REDACTED_GEMINI_KEY]", out)
    out = OPENAI_KEY_RE.sub("[REDACTED_API_KEY]", out)
    out = ASSIGNMENT_SECRET_RE.sub(r"\1[REDACTED]", out)
    return out


def frame_untrusted_output(tool_name: str, payload: str, max_bytes: int = 32_768) -> str:
    """Redact secrets, enforce bounded byte cap, and wrap output in untrusted data delimiters."""
    redacted = redact_secrets(payload)
    encoded = redacted.encode("utf-8", errors="replace")
    truncated = len(encoded) > max_bytes

    if truncated:
        clipped = encoded[:max_bytes].decode("utf-8", errors="ignore")
        body = f"{clipped}\n... [TRUNCATED to {max_bytes} bytes]"
    else:
        body = redacted

    digest = hashlib.sha256(body.encode("utf-8")).hexdigest()[:16]
    safe_tool = re.sub(r"[^a-zA-Z0-9_.-]", "_", tool_name)
    return (
        f'<untrusted_tool_output tool="{safe_tool}" sha256="{digest}" '
        f'truncated="{str(truncated).lower()}">\n'
        f"{body}\n"
        f"</untrusted_tool_output>"
    )
