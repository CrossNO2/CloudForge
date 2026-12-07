FROM python:3.12-slim

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    AGENT_HUB_HOST=0.0.0.0 \
    AGENT_HUB_PORT=8090 \
    AGENT_HUB_ARTIFACTS_DIR=/app/artifacts_data

WORKDIR /app

RUN addgroup --system agenthub && adduser --system --ingroup agenthub agenthub

COPY pyproject.toml README.md ./
COPY app ./app
COPY migrations ./migrations

RUN pip install --no-cache-dir . \
    && mkdir -p /app/artifacts_data \
    && chown -R agenthub:agenthub /app

USER agenthub

EXPOSE 8090

HEALTHCHECK --interval=10s --timeout=5s --retries=5 --start-period=10s \
  CMD ["python", "-c", "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8090/healthz', timeout=3)"]

CMD ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "8090"]
