"""OpenTelemetry tracing & structured span export for Agent Hub workflows."""

from __future__ import annotations

from contextlib import contextmanager
from typing import Any, Iterator

from opentelemetry import trace
from opentelemetry.sdk.resources import Resource
from opentelemetry.sdk.trace import ReadableSpan, TracerProvider
from opentelemetry.sdk.trace.export import SimpleSpanProcessor
from opentelemetry.sdk.trace.export.in_memory_span_exporter import InMemorySpanExporter
from opentelemetry.trace import Status, StatusCode

from .security import redact_secrets


class WorkflowTracer:
    """Isolated OpenTelemetry TracerProvider recording redacted workflow/agent/tool spans."""

    def __init__(self, service_name: str = "cloudforge-agent-hub-api") -> None:
        self.exporter = InMemorySpanExporter()
        self.provider = TracerProvider(resource=Resource.create({"service.name": service_name}))
        self.provider.add_span_processor(SimpleSpanProcessor(self.exporter))
        self._tracer = self.provider.get_tracer(service_name, "0.1.0")

    @staticmethod
    def _sanitize_attributes(attributes: dict[str, Any] | None) -> dict[str, str | int | float | bool]:
        clean: dict[str, str | int | float | bool] = {}
        if not attributes:
            return clean
        for key, value in attributes.items():
            if isinstance(value, (bool, int, float)):
                clean[str(key)] = value
            elif value is not None:
                clean[str(key)] = redact_secrets(str(value))[:500]
        return clean

    @contextmanager
    def start_span(
        self,
        name: str,
        attributes: dict[str, Any] | None = None,
    ) -> Iterator[trace.Span]:
        sanitized = self._sanitize_attributes(attributes)
        with self._tracer.start_as_current_span(name, attributes=sanitized) as span:
            try:
                yield span
            except Exception as exc:
                span.set_status(Status(StatusCode.ERROR, redact_secrets(str(exc))[:300]))
                span.record_exception(exc)
                raise

    @staticmethod
    def _serialize_span(span: ReadableSpan) -> dict[str, Any]:
        ctx = span.get_span_context()
        parent = span.parent
        start_ns = span.start_time or 0
        end_ns = span.end_time or start_ns
        return {
            "trace_id": format(ctx.trace_id, "032x"),
            "span_id": format(ctx.span_id, "016x"),
            "parent_span_id": format(parent.span_id, "016x") if parent else None,
            "name": span.name,
            "status": span.status.status_code.name,
            "duration_ms": round((end_ns - start_ns) / 1_000_000.0, 3),
            "attributes": dict(span.attributes or {}),
        }

    def get_spans_for_workflow(self, workflow_id: str) -> list[dict[str, Any]]:
        spans = self.exporter.get_finished_spans()
        return [
            self._serialize_span(s)
            for s in spans
            if (s.attributes or {}).get("workflow.id") == workflow_id
        ]
