"""Unit tests for secret redaction, untrusted output framing, and stderr audit logging."""

from __future__ import annotations

import json

from common.audit import ToolAuditLogger
from common.security import frame_untrusted_output, redact_secrets


def test_redact_secrets_masks_tokens_dsns_and_api_keys() -> None:
    sample = (
        "Authorization: Bearer super_secret_bearer_token_12345\n"
        "JWT=eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTYifQ.signaturepart123\n"
        "DATABASE_URL=postgres://clubhub:SecretPass99@localhost:5433/member_db\n"
        "AWS=AKIAIOSFODNN7EXAMPLE\n"
        "GEMINI_API_KEY=AIzaSyDummyKeyValue1234567890abcd\n"
    )
    redacted = redact_secrets(sample)
    assert "super_secret_bearer_token_12345" not in redacted
    assert "signaturepart123" not in redacted
    assert "SecretPass99" not in redacted
    assert "AKIAIOSFODNN7EXAMPLE" not in redacted
    assert "AIzaSyDummyKeyValue1234567890abcd" not in redacted
    assert "[REDACTED_JWT]" in redacted
    assert "[REDACTED_PASSWORD]" in redacted
    assert "[REDACTED_AWS_KEY]" in redacted
    assert "[REDACTED_GEMINI_KEY]" in redacted


def test_frame_untrusted_output_wraps_and_truncates() -> None:
    payload = "A" * 500
    framed = frame_untrusted_output("read_file_range", payload, max_bytes=100)
    assert framed.startswith('<untrusted_tool_output tool="read_file_range" sha256="')
    assert 'truncated="true">' in framed
    assert "[TRUNCATED to 100 bytes]" in framed
    assert framed.endswith("</untrusted_tool_output>")


def test_audit_logger_writes_only_to_stderr_and_redacts_args(capsys, tmp_path) -> None:
    log_file = tmp_path / "audit.jsonl"
    logger = ToolAuditLogger("test-server", log_path=log_file)
    logger.record(
        tool="read_file_range",
        status="OK",
        latency_ms=4.2,
        args={"path": "README.md", "dsn": "postgres://user:TopSecretPass@localhost:5432/db"},
    )

    captured = capsys.readouterr()
    assert captured.out == ""
    err_entry = json.loads(captured.err.strip())
    assert err_entry["tool"] == "read_file_range"
    assert err_entry["status"] == "OK"
    assert "TopSecretPass" not in captured.err
    assert log_file.is_file()
    assert "TopSecretPass" not in log_file.read_text(encoding="utf-8")
