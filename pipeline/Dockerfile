# ─────────────────────────────────────────────────────────────────────────────
# Weather Analytics — Pipeline (ingestão em Go 1.24 + dbt-bigquery)
#
# Multi-stage: stage 1 compila o binário estático `weather-ingest` em Go 1.24;
# stage 2 mantém intacto o ambiente `dbt-bigquery` + `run_pipeline.sh`.
# Contexto de build: raiz do repositório.
# ─────────────────────────────────────────────────────────────────────────────
FROM golang:1.26-alpine AS ingest-builder

WORKDIR /src/ingest

COPY ingest/go.mod ingest/go.sum ./
RUN go mod download

COPY ingest/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/weather-ingest ./cmd/ingest

# ─────────────────────────────────────────────────────────────────────────────
FROM python:3.11-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
    git \
    curl \
    ca-certificates \
    && rm -rf /var/lib/apt/lists/*

COPY pipeline/requirements.txt /tmp/requirements.txt
RUN pip install --no-cache-dir -r /tmp/requirements.txt && rm /tmp/requirements.txt

COPY --from=ingest-builder /out/weather-ingest /usr/local/bin/weather-ingest

WORKDIR /app

# Copia o pipeline e o projeto dbt
COPY pipeline/ /app/pipeline/
COPY dbt/      /app/dbt/

# Usa o profiles.yml.example como profiles.yml do container.
# Valores sensíveis são injetados em runtime via variáveis de ambiente.
RUN cp /app/pipeline/dbt_profiles.yml.example /app/pipeline/profiles.yml

# Instala pacotes dbt no build da imagem (evita download em todo run do cron)
RUN dbt deps --project-dir /app/dbt --profiles-dir /app/pipeline --no-use-colors

CMD ["bash", "/app/pipeline/run_pipeline.sh"]
