# Steering — Weather Analytics

Documentação técnica da arquitetura em regime deste repositório: datasets,
fluxo de dados, modelagem dbt e convenções da camada de serving. Detalhes
físicos de infraestrutura (paths de servidor, IPs, mecanismo exato de deploy)
ficam fora deste repositório por segurança.

## Fluxo de dados

```
 ┌──────────────────────┐
 │   Open-Meteo API     │  REST JSON, gratuita, sem autenticação
 └──────────┬───────────┘
            │  HTTP GET em lotes (50 coords/req), retry + backoff, 1x/dia
            ▼
 ┌──────────────────────────────────────────────────────┐
 │   pipeline/ingest.py (Python)                        │
 │   Fetch → validação de falhas → swap no BigQuery     │
 └──────────────────┬───────────────────────────────────┘
                    │
                    ▼
             ┌──────────────────────────────┐
             │   BigQuery — dataset          │
             │   weather_raw                 │
             │                               │
             │   open_meteo_daily            │
             │   open_meteo_hourly           │
             └──────────────┬────────────────┘
                            │
                            │  dbt source freshness + dbt build
                            ▼
             ┌──────────────────────────────────────────┐
             │   BigQuery — datasets                     │
             │                                          │
             │   staging.*      (views deduplicadas)    │
             │   intermediate.* (view — rolling 30d)    │
             │   marts.*        (tabelas particionadas) │
             │   seeds.*        (locations: 295 mun.)   │
             │                                          │
             │   mart_climate__daily_facts               │
             │   mart_climate__hourly_facts               │
             │   mart_climate__alerts                    │
             │   dim_datas                               │
             └──────────────┬───────────────────────────┘
                            │
                            │  google-cloud-bigquery (Python SDK)
                            ▼
             ┌──────────────────────────────────────────┐
             │   Dashboard FastAPI (api/ + web/)        │
             │   10 páginas (Jinja2 + ECharts)          │
             │   + endpoints JSON /api/v1               │
             └──────────────────────────────────────────┘
```

### Estratégia incremental e retenção
- `mart_climate__daily_facts` e `mart_climate__hourly_facts` são `materialized='incremental'` com `incremental_strategy='merge'` e **`incremental_predicates`** (90 dias em `daily_facts`, 30 dias em `hourly_facts`) para podar partições no BigQuery sem full scan e sem risco de sobrescrever dias anteriores de uma partição mensal.
- `open_meteo_daily` não possui expiração para preservar a janela móvel de 30 dias calendário (`order by unix_date(date) range between 29 preceding and current row`) em `int_weather__daily_enriched`.
- `open_meteo_hourly` expira em ~450 dias; o histórico consolidado permanece em `mart_climate__hourly_facts`.
- `mart_climate__alerts` é `materialized='table'` (reconstruída a partir de `mart_climate__daily_facts`), com granularidade de **1 linha por `(location_id, date, alert_type)`** via `UNNEST`, particionada por mês e clusterizada por `severity`, `alert_type` e `mesoregion`.

### `intermediate` é dataset físico no BigQuery
`dbt_project.yml` define `intermediate: +materialized: ephemeral` como padrão da pasta, mas `int_weather__daily_enriched.sql` sobrescreve explicitamente para `materialized='view'` no schema `intermediate`. A service account do pipeline precisa de permissão de escrita nesse dataset.

## Lineage dbt

```
weather_raw.open_meteo_daily  ──► stg_weather__daily ──► int_weather__daily_enriched (view)
                                                                    │
seeds.locations ────────────────────────────────────────────────────┤
                                                                    │
                                                       ┌────────────┴────────────┐
                                                       │                         │
                                             mart_climate__daily_facts   mart_climate__alerts
                                             (incremental, part. mês)    (table, multi-evento,
                                                                          lê de daily_facts)

weather_raw.open_meteo_hourly ──► stg_weather__hourly ──► mart_climate__hourly_facts
                                                           (incremental, part. dia)

dbt_date ──► dim_datas (table, calendário 2024–2030 + estações do Hemisfério Sul)
```

## Execução do pipeline

Rodado 1×/dia via `pipeline/run_pipeline.sh` (com `dbt-bigquery==1.9.1` / `dbt-core 1.12.8`, validado por `dbt parse` e `pytest` no CI):
1. `python /app/pipeline/ingest.py` — coleta em lotes da Open-Meteo e grava no BigQuery apenas se a taxa de falhas ficar abaixo de `INGEST_MAX_FAILURE_RATE` (10%). Aborta o job em caso de erro crítico.
2. `dbt source freshness` — verifica SLA de atualização (`warn_after: 25h`, `error_after: 49h`).
3. `dbt build` — executa `seed`, `run` e `test` em ordem de DAG (falhas em `staging` bloqueiam a atualização dos `marts`). Os pacotes dbt são instalados no build da imagem (`pipeline/Dockerfile`).

### Enriquecimento geográfico (`seeds.locations` e malha IBGE)
- `dbt/seeds/locations.csv` contém os 295 municípios de SC com `altitude_m` real (obtida via Open-Meteo Elevation API) e macrorregião (crosswalk FECAM/SAS).
- `web/public/sc-municipios.geojson` armazena a malha simplificada do IBGE (120 KB), reconciliada 295/295 com `locations.csv` e servida estaticamente em `/static/api/sc-municipios.geojson` (carregada sob demanda na página `/temperatura`, fora do bundle JS principal).

## Credenciais GCP — privilégio mínimo

- **Pipeline (`GOOGLE_APPLICATION_CREDENTIALS_PIPELINE`):** roles `BigQuery Data Editor` + `BigQuery Job User`.
- **Dashboard (`GOOGLE_APPLICATION_CREDENTIALS_API`):** roles `BigQuery Data Viewer` + `BigQuery Job User`.

## Convenções da camada de serving (`api/` + `web/`)

- **Âncora no dado real:** filtros de período ancoram em `MAX(date)` da tabela consultada (`api/app/utils/bigquery.py::max_date`), nunca em `CURRENT_DATE()`.
- **Cache em processo:**
  - Client BigQuery: singleton via `@lru_cache(maxsize=1)`.
  - Listas de referência (`/api/v1/ref/mesorregioes`, `/api/v1/ref/cidades`, `/api/v1/horario/cidades`): `@lru_cache(maxsize=1)`.
  - `max_date()` / `min_date()`: cache em memória com TTL configurável (`BIGQUERY_META_TTL_SECONDS`, padrão `300s`).
  - Demais queries analíticas: sem cache de aplicação, aproveitando o cache server-side de 24h do BigQuery para SQL parametrizado idêntico.
- **Rotas e menu:** fonte única em `PAGES` (`api/app/main.py`). URLs antigas do Streamlit e páginas consolidadas respondem `308` preservando a query string.
- **Padrão visual e DataViz:**
  - Ícones via biblioteca SVG interna (`api/app/templates/_icons.html`, estilo Lucide, sem emojis de sistema e sem CDN externo).
  - Tema unificado ECharts Light/Dark (`weather-light` / `weather-dark`) centralizado em `web/src/ui.ts`.
  - Exportação CSV (UTF-8 com BOM) nas tabelas de relatório em `web/src/table.ts`.
  - Observabilidade e sazonalidade expostas na Home via `/api/v1/ref/pipeline-health` e `/api/v1/temperatura/sazonal` (join com `dim_datas`).
- **`generate_schema_name`:** macro em `dbt/macros/weather_utils.sql` materializa schemas exatamente como configurados (`staging`, `intermediate`, `marts`, `seeds`), sem prefixo do dataset base.
- **`mesoregion`:** contém as 8 macrorregiões de Santa Catarina (crosswalk FECAM/SAS no seed `locations.csv`); o nome da coluna é preservado por compatibilidade histórica.

## Referências
- [`docs/adr/001-hardening-ingestao-e-modelagem-dbt.md`](../adr/001-hardening-ingestao-e-modelagem-dbt.md)
- [`docs/adr/002-consolidacao-dashboard-e-melhorias-dataviz.md`](../adr/002-consolidacao-dashboard-e-melhorias-dataviz.md)
