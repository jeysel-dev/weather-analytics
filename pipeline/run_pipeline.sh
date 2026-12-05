#!/bin/bash
# Pipeline principal: ingestão + freshness + dbt build (seed + run + test em ordem de DAG)
# Chamado pelo cron via docker compose run --rm weather-pipeline

set -euo pipefail

LOG_DIR=/app/logs
LOG_FILE="$LOG_DIR/pipeline_$(date +%Y%m%d).log"

mkdir -p "$LOG_DIR"

exec > >(tee -a "$LOG_FILE") 2>&1

echo ""
echo "════════════════════════════════════════════"
echo "  Weather Analytics Pipeline"
echo "  Início: $(date '+%Y-%m-%d %H:%M:%S')"
echo "════════════════════════════════════════════"

DBT_FLAGS="--project-dir /app/dbt --profiles-dir /app/pipeline --no-use-colors"

# ── Passo 1: Ingestão Open-Meteo → BigQuery ──────────────────────────────────
echo ""
echo "--- [1/3] Ingestão Open-Meteo → BigQuery ---"
if python /app/pipeline/ingest.py; then
    echo "✓ Ingestão concluída"
else
    echo "✗ ERRO: Ingestão falhou acima do limite tolerado — abortando antes do dbt"
    echo "Pipeline abortado em: $(date '+%Y-%m-%d %H:%M:%S')"
    exit 1
fi

# ── Passo 2: dbt source freshness ────────────────────────────────────────────
echo ""
echo "--- [2/3] dbt source freshness ---"
if dbt source freshness $DBT_FLAGS; then
    echo "✓ Fontes dentro do SLA de freshness"
else
    echo "⚠ AVISO: Freshness fora do SLA configurado (continuando para dbt build)"
fi

# ── Passo 3: dbt build (seed → staging → test → intermediate → marts → test) ─
echo ""
echo "--- [3/3] dbt build ---"
if dbt build $DBT_FLAGS; then
    echo "✓ dbt build concluído com todos os testes verdes"
else
    echo "✗ ERRO: dbt build falhou"
    echo "Pipeline abortado em: $(date '+%Y-%m-%d %H:%M:%S')"
    exit 1
fi

# ── Resumo ───────────────────────────────────────────────────────────────────
echo ""
echo "════════════════════════════════════════════"
echo "  Resumo: 3/3 passos concluídos"
echo "  Fim:    $(date '+%Y-%m-%d %H:%M:%S')"
echo "════════════════════════════════════════════"
