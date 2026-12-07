"""Secret redaction, untrusted data framing, and non-overlapping file ownership guards."""

from __future__ import annotations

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
    """Redact credentials, tokens, and API keys before LLM calls, DB persistence, or logs."""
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


def frame_untrusted_data(source: str, content: str) -> str:
    """Wrap repository excerpts or tool outputs in explicit untrusted delimiters."""
    safe_source = re.sub(r"[^a-zA-Z0-9_./-]", "_", source)
    return f'<untrusted_data source="{safe_source}">\n{redact_secrets(content)}\n</untrusted_data>'


def validate_non_overlapping_ownership(file_map: dict[str, list[str]]) -> list[str]:
    """Return sorted file paths claimed by more than one specialist agent."""
    owners_by_file: dict[str, set[str]] = {}
    for agent_id, paths in file_map.items():
        for raw_path in paths:
            norm = raw_path.strip().replace("\\", "/")
            if not norm:
                continue
            owners_by_file.setdefault(norm, set()).add(agent_id)
    return sorted(path for path, owners in owners_by_file.items() if len(owners) > 1)
