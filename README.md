# Weather Analytics — Pipeline & Dashboard Climático de Santa Catarina

[![Dashboard ao vivo](https://img.shields.io/badge/Dashboard-weather.jeysel.dev-2563EB?style=flat-square)](https://weather.jeysel.dev)
[![Licença: MIT](https://img.shields.io/badge/License-MIT-10B981?style=flat-square)](LICENSE)

Projeto end-to-end de **Analytics Engineering** que coleta dados climáticos diários e horários dos **295 municípios de Santa Catarina** a partir da API pública [Open-Meteo](https://open-meteo.com/), modela a camada analítica no **BigQuery** com **dbt** e disponibiliza um painel interativo em **FastAPI + TypeScript/ECharts**.

🔗 **Aplicação em produção:** [https://weather.jeysel.dev](https://weather.jeysel.dev)

![Dashboard Weather Analytics — Home](docs/images/home-weather.png)

---

## Arquitetura e Linhagem de Dados

```mermaid
flowchart LR
    API["Open-Meteo API<br/>(295 municípios de SC)"] -->|Lotes de 50 coords<br/>retry + backoff| ING["pipeline/ingest.py<br/>(Python)"]
    ING -->|Fetch → validação → swap| RAW[("BigQuery<br/>weather_raw")]
    RAW --> STG["dbt: staging<br/>stg_weather__daily<br/>stg_weather__hourly<br/>(views deduplicadas)"]
    SEED["dbt: seeds<br/>locations.csv<br/>(295 municípios)"] --> INT["dbt: intermediate<br/>int_weather__daily_enriched<br/>(rolling 30d calendário)"]
    STG --> INT
    INT --> DAILY[("marts<br/>mart_climate__daily_facts<br/>incremental · part. mês")]
    STG --> HOURLY[("marts<br/>mart_climate__hourly_facts<br/>incremental · part. dia")]
    SEED --> HOURLY
    DAILY --> ALERTS[("marts<br/>mart_climate__alerts<br/>multi-evento · part. mês")]
    DAILY --> WEB["FastAPI + Jinja2<br/>+ Vite/TypeScript/ECharts"]
    HOURLY --> WEB
    ALERTS --> WEB
```

| Camada | Tecnologia | Responsabilidade |
|---|---|---|
| **Ingestão** | Python (`pipeline/ingest.py`) | Coleta em lotes (50 municípios/request) com `urllib3.Retry` e gravação segura (*fetch → validação → replace*) em `weather_raw.*` |
| **Warehouse** | Google BigQuery | Datasets `weather_raw`, `staging`, `intermediate`, `marts` e `seeds` (`southamerica-east1`) |
| **Transformação & Qualidade** | dbt (`dbt-bigquery`) | Modelagem em camadas, testes genéricos/singulares, `source freshness` e execução via `dbt build` |
| **Serving & Frontend** | FastAPI + Jinja2 + Vite/TypeScript + ECharts | 10 páginas analíticas e endpoints `/api/v1/*` com queries parametrizadas e cache TTL de metadados |
| **CI/CD** | GitHub Actions + GHCR | Testes automatizados (`pytest`), smoke test de container e publicação de imagens Docker |

---

## Modelagem dbt & Qualidade de Dados

O núcleo do projeto vive em [`dbt/`](dbt/), seguindo a convenção `staging → intermediate → marts`:

| Modelo | Camada | Materialização | Granularidade | Otimização BigQuery |
|---|---|---|---|---|
| `stg_weather__daily` | Staging | `view` | 1 linha por `(location_id, date)` | Deduplicação por `_extracted_at DESC` |
| `stg_weather__hourly` | Staging | `view` | 1 linha por `(location_id, observed_at)` | Deduplicação por `_extracted_at DESC` |
| `int_weather__daily_enriched` | Intermediate | `view` | 1 linha por `(location_id, date)` | Join com `seeds.locations`, `daylight_hours` e médias móveis de 30 dias calendário (`RANGE`) |
| `mart_climate__daily_facts` | Mart | `incremental` (`merge`) | `(location_id, date)` | Partição mensal + cluster `(location_id, year_month)` + `incremental_predicates` (90d) |
| `mart_climate__hourly_facts` | Mart | `incremental` (`merge`) | `(location_id, observed_at)` | Partição diária + cluster `(location_id, mesoregion)` + `incremental_predicates` (30d) |
| `mart_climate__alerts` | Mart | `table` | `(location_id, date, alert_type)` | Multi-evento via `UNNEST`, limiares via `vars`, partição mensal + cluster `(severity, alert_type, mesoregion)` |
| `dim_datas` | Mart | `table` | 1 linha por data (2024–2030) | Dimensão calendário em português + estações do Hemisfério Sul |

### Testes e Governança
- **Execução em ordem de DAG (`dbt build`):** falhas em `staging` interrompem o pipeline antes de propagar dados inválidos aos `marts`.
- **Testes genéricos:** unicidade e não-nulidade de `surrogate_key`, `accepted_values` em classes de precipitação/UV/alertas e `accepted_range` físico (temperaturas, umidade, chuva, vento, `daylight_hours`).
- **Testes singulares (`dbt/tests/`):** integridade referencial de alertas (`test_alerts_have_valid_location`), consistência térmica (`test_temp_min_less_than_max`), detecção de lacunas (`test_no_date_gaps_per_location`), unicidade da chave composta (`test_unique_daily_facts_pk`) e frescor por município (`test_raw_data_freshness`).
- **Freshness na fonte:** `dbt source freshness` monitora `_extracted_at` com SLA de alerta em 25h e erro em 49h.

---

## Principais Decisões de Engenharia (ADRs)

| Decisão | Motivação | Referência |
|---|---|---|
| **Ingestão direta Python → BigQuery** (substituindo Airflow + PostgreSQL) | Reduz complexidade operacional e custo de infraestrutura para o volume diário de 295 municípios | — |
| **Batching Open-Meteo + ordem *fetch → replace*** | Reduz de 295 para 6 chamadas HTTP com retry exponencial e impede perda de dados em `weather_raw` se a API falhar | [ADR-001](docs/adr/001-hardening-ingestao-e-modelagem-dbt.md) |
| **`MERGE` incremental com `incremental_predicates`** | Poda partições no destino do BigQuery sem exigir `insert_overwrite` mensal (que sobrescreveria dias anteriores do mês) | [ADR-001](docs/adr/001-hardening-ingestao-e-modelagem-dbt.md) |
| **`mart_climate__alerts` multi-evento via `UNNEST`** | Evita descarte de eventos simultâneos (ex.: chuva intensa + vendaval no mesmo dia) com leitura única da fato diária | [ADR-001](docs/adr/001-hardening-ingestao-e-modelagem-dbt.md) |
| **Migração Streamlit → FastAPI + Vite/ECharts** | Elimina reruns completos de página no BigQuery, melhora responsividade mobile e padroniza rotas + menu em uma única estrutura (`PAGES`) | [Spec 006](docs/specs/006-arquitetura-frontend-fastapi/spec.md) |
| **Consolidação 13 → 10 páginas + melhorias de DataViz** | Remove páginas redundantes (com redirects `308`), substitui pizza por barra horizontal e desempilha 3 eixos Y em 2 painéis sincronizados | [ADR-002](docs/adr/002-consolidacao-dashboard-e-melhorias-dataviz.md) |
| **Âncora em `MAX(date)` + 2 Service Accounts separadas** | Filtros nunca quebram se o batch atrasar; pipeline (`Data Editor`) e dashboard (`Data Viewer`) operam com privilégio mínimo | [Steering](docs/steering/weather-analytics.md) |

---

## Dashboard (10 Páginas)

- **Início (`/`):** KPIs gerais, tabela de **Extremos e Recordes dos últimos 30 dias em SC**, **Sazonalidade via `dim_datas`** e **Observabilidade do pipeline**.
- **Temperatura (`/temperatura`):** **Mapa coroplético de SC (295 municípios)**, rankings de calor/frio, tendência por macrorregião, heatmap de anomalia térmica e **dispersão Altitude × Temperatura**.
- **Precipitação (`/precipitacao`):** ranking acumulado, distribuição por intensidade em barras horizontais, heatmap regional e tabela detalhada (Top 20).
- **Alertas (`/alertas`):** resumo por severidade, ocorrências por tipo, ranking de municípios e histórico filtrável.
- **Horário (`/horario`):** séries horárias, padrão 24h em 2 painéis sincronizados e aba **Resumo & Extremos**.
- **Cidades (`/cidades`):** perfil completo de um município (temperatura, chuva, vento, UV e alertas).
- **Comparativo (`/comparativo`):** até 3 cidades lado a lado, heatmap de chuva e comparação *Dia vs. Média Histórica*.
- **Relatórios:** *Relatório por Cidade* (`/relatorio-cidade`), *Consolidado Mensal* (`/relatorio-mensal`) e *Por Macrorregião* (`/relatorio-macrorregiao`), com deep links na URL e **exportação CSV**.

---

## Estrutura do Repositório

```text
weather-analytics/
├── pipeline/       # Ingestão Open-Meteo → BigQuery + Dockerfile + run_pipeline.sh + testes unitários
├── dbt/            # Modelos (staging, intermediate, marts), macros, seeds e testes de qualidade
├── api/            # FastAPI (rotas Jinja2, endpoints /api/v1, schemas Pydantic, BigQuery client, pytest)
├── web/            # Frontend TypeScript + Vite + ECharts (build em api/app/static)
├── deploy/         # Templates de crontab, manifests k8s e runbooks de manutenção
├── docs/           # ADRs (docs/adr/), arquitetura (docs/steering/) e histórico de specs
└── .github/        # Workflows CI/CD (testes + build/push de imagens no GHCR)
```

---

## Como Executar Localmente

### 1. Credenciais GCP
Configure duas Service Accounts distintas (privilégio mínimo):
- **Pipeline (`GOOGLE_APPLICATION_CREDENTIALS_PIPELINE`):** `BigQuery Data Editor` + `BigQuery Job User`
- **API (`GOOGLE_APPLICATION_CREDENTIALS_API`):** `BigQuery Data Viewer` + `BigQuery Job User`

### 2. Pipeline e dbt
```bash
# Copie pipeline/dbt_profiles.yml.example para pipeline/profiles.yml e exporte
# GCP_PROJECT_ID e GOOGLE_APPLICATION_CREDENTIALS_PIPELINE
python pipeline/ingest.py --days 2
dbt deps  --project-dir dbt --profiles-dir pipeline
dbt build --project-dir dbt --profiles-dir pipeline
```

### 3. Dashboard (Frontend + API)
```bash
# 1. Build do frontend (gera api/app/static + manifest do Vite)
cd web && npm ci && npm run build && cd ..

# 2. Copie api/.env.example para api/.env e preencha as variáveis
cd api
python -m venv .venv && source .venv/bin/activate
pip install -r requirements-dev.txt
uvicorn app.main:app --reload --port 8000
```

### 4. Testes Automatizados
```bash
# Testes do pipeline (sem credencial GCP)
PYTHONPATH=pipeline pytest -v pipeline/tests

# Testes da API (sem credencial GCP)
cd api && pytest -v
```

---

## Licença

Código, modelos dbt e documentação sob licença **[MIT](LICENSE)**.  
Dados climáticos fornecidos pela [Open-Meteo](https://open-meteo.com/) sob [CC BY 4.0](https://open-meteo.com/en/licence).
