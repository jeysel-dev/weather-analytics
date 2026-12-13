# Weather Analytics — Pipeline & Dashboard Climático de Santa Catarina

[![Dashboard ao vivo](https://img.shields.io/badge/Dashboard-weather.jeysel.dev-2563EB?style=flat-square)](https://weather.jeysel.dev)
[![Licença: MIT](https://img.shields.io/badge/License-MIT-10B981?style=flat-square)](LICENSE)

Projeto end-to-end de **Analytics Engineering** que coleta dados climáticos diários e horários dos **295 municípios de Santa Catarina** a partir da API pública [Open-Meteo](https://open-meteo.com/), modela a camada analítica no **BigQuery** com **dbt** e disponibiliza um painel interativo em **Go 1.26 (Chi + Huma v2 + `html/template`) + TypeScript/ECharts** — com **zero código Python autoral** (apenas `dbt-bigquery` mantido no núcleo analítico).

🔗 **Aplicação em produção:** [https://weather.jeysel.dev](https://weather.jeysel.dev)

![Dashboard Weather Analytics — Home](docs/images/home-weather.png)

---

## Arquitetura e Linhagem de Dados

```mermaid
flowchart LR
    API["Open-Meteo API<br/>(295 municípios de SC)"] -->|Lotes de 50 coords<br/>goroutines + retry| ING["ingest/<br/>(Go 1.26 CLI)"]
    ING -->|Fetch → validação → swap| RAW[("BigQuery<br/>weather_raw")]
    RAW --> STG["dbt: staging<br/>stg_weather__daily<br/>stg_weather__hourly<br/>(views deduplicadas)"]
    SEED["dbt: seeds<br/>locations.csv<br/>(295 municípios)"] --> INT["dbt: intermediate<br/>int_weather__daily_enriched<br/>(rolling 30d calendário)"]
    STG --> INT
    INT --> DAILY[("marts<br/>mart_climate__daily_facts<br/>incremental · part. mês")]
    STG --> HOURLY[("marts<br/>mart_climate__hourly_facts<br/>incremental · part. dia")]
    SEED --> HOURLY
    DAILY --> MESO[("marts<br/>mart_climate__mesoregion_daily<br/>table · 8 linhas/dia")]
    DAILY --> SEAS[("marts<br/>mart_climate__seasonal<br/>table · 4 estações")]
    DIM[("marts<br/>dim_datas<br/>calendário 2024–2030")] --> SEAS
    DAILY --> ALERTS[("marts<br/>mart_climate__alerts<br/>multi-evento · part. mês")]
    DAILY --> WEB["Go 1.26 (Chi + Huma v2)<br/>+ html/template + Vite/ECharts"]
    MESO --> WEB
    SEAS --> WEB
    HOURLY --> WEB
    ALERTS --> WEB
```

| Camada | Tecnologia | Responsabilidade |
|---|---|---|
| **Ingestão** | Go 1.26 (`ingest/`) | Binário estático (`weather-ingest`) com coleta concorrente em lotes (50 municípios/request), retry exponencial + `Retry-After` e gravação segura (*fetch → validação → replace*) via BigQuery Load Job NDJSON em `weather_raw.*` |
| **Warehouse** | Google BigQuery | Datasets `weather_raw`, `staging`, `intermediate`, `marts` e `seeds` (`southamerica-east1`) |
| **Transformação & Qualidade** | dbt (`dbt-bigquery`) | Modelagem em camadas, testes genéricos/singulares, `source freshness` e execução via `dbt build` |
| **Serving & Frontend** | Go 1.26 (`chi/v5` + `Huma v2` + `html/template` + `embed.FS`) + Vite/TypeScript + ECharts | 10 páginas analíticas, OpenAPI 3.1 (`/openapi.json`, `/docs`), `/health` + `/ready` (BigQuery `SELECT 1` com coalescing) e 13 domínios `/api/v1/*` com queries parametrizadas (`GROUPING SETS`, poda de partição `date`, `MaxBytesBilled`) e cache TTL thread-safe; imagem `distroless` ([medições](#medições-da-migração-para-go)) |
| **CI/CD** | GitHub Actions + GHCR | Testes automatizados (`go test -v -race ./...`), `dbt parse`, smoke test de container `--read-only`, publicação de imagens Docker e Dependabot semanal (Go, npm e actions) |

---

## Modelagem dbt & Qualidade de Dados

O núcleo do projeto vive em [`dbt/`](dbt/), seguindo a convenção `staging → intermediate → marts`. Comandos, linhagem e limiares de alerta estão em [`dbt/README.md`](dbt/README.md):

| Modelo | Camada | Materialização | Granularidade | Otimização BigQuery |
|---|---|---|---|---|
| `stg_weather__daily` | Staging | `view` | 1 linha por `(location_id, date)` | Deduplicação por `_extracted_at DESC` |
| `stg_weather__hourly` | Staging | `view` | 1 linha por `(location_id, observed_at)` | Deduplicação por `_extracted_at DESC` |
| `int_weather__daily_enriched` | Intermediate | `view` | 1 linha por `(location_id, date)` | Join com `seeds.locations`, `daylight_hours` e médias móveis de 30 dias calendário (`RANGE`) |
| `mart_climate__daily_facts` | Mart | `incremental` (`merge`) | `(location_id, date)` | Partição mensal + cluster `(location_id, year_month)` + `incremental_predicates` (90d) |
| `mart_climate__hourly_facts` | Mart | `incremental` (`merge`) | `(location_id, observed_at)` | Partição diária + cluster `(location_id, mesoregion)` + `incremental_predicates` (30d) |
| `mart_climate__alerts` | Mart | `table` | `(location_id, date, alert_type)` | Multi-evento via `UNNEST`, limiares via `vars`, partição mensal + cluster `(severity, alert_type, mesoregion)` |
| `mart_climate__mesoregion_daily` | Mart | `table` | `(date, mesoregion)` | Pré-agregação diária das 8 macrorregiões (8 linhas/dia vs. 295), cluster `(date, mesoregion)` |
| `mart_climate__seasonal` | Mart | `table` | `estacao` (4 linhas) | Resumo sazonal pré-calculado 1×/dia; elimina full scan na Home |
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
| **Batching Open-Meteo + ordem *fetch → replace*** | Reduz de 295 para 6 chamadas HTTP com retry exponencial e impede perda de dados em `weather_raw` se a API falhar | [ADR-001](docs/adr/001-hardening-ingestao-e-modelagem-dbt.md) |
| **`MERGE` incremental com `incremental_predicates`** | Poda partições no destino do BigQuery sem exigir `insert_overwrite` mensal (que sobrescreveria dias anteriores do mês) | [ADR-001](docs/adr/001-hardening-ingestao-e-modelagem-dbt.md) |
| **`mart_climate__alerts` multi-evento via `UNNEST`** | Evita descarte de eventos simultâneos (ex.: chuva intensa + vendaval no mesmo dia) com leitura única da fato diária | [ADR-001](docs/adr/001-hardening-ingestao-e-modelagem-dbt.md) |
| **Consolidação 13 → 10 páginas + melhorias de DataViz** | Remove páginas redundantes (com redirects `308`), substitui pizza por barra horizontal e desempilha 3 eixos Y em 2 painéis sincronizados | [ADR-002](docs/adr/002-consolidacao-dashboard-e-melhorias-dataviz.md) |
| **Migração da ingestão e Serving API para Go 1.26** | Eficiência: menor uso de recursos (memória e imagem), binário compilado estático, menor superfície de ataque (distroless sem shell, non-root, `readOnlyRootFilesystem`) e mais vazão por CPU, eliminando 100% do Python autoral e preservando `dbt-bigquery` e contratos `/api/v1/*`. Resultados em [Medições da migração para Go](#medições-da-migração-para-go) | [ADR-003](docs/adr/003-migracao-ingestao-e-api-para-go.md) |
| **Âncora em `MAX(date)` + 2 Service Accounts separadas** | Filtros nunca quebram se o batch atrasar; pipeline (`Data Editor`) e dashboard (`Data Viewer`) operam com privilégio mínimo | [Steering](docs/steering/weather-analytics.md) |

### Medições da migração para Go

API em Python/FastAPI → API em Go, medidas em 12/12/2026. Nenhuma consulta ao BigQuery foi medida:

- **Imagem da API:** 242,4 MB → 31,8 MB descomprimida; 81,7 MB → 11,0 MB no registry (imagens publicadas no GHCR).
- **Memória ociosa:** 60 MiB → 8,6 MiB (local, 30 s após subir, 1 CPU).
- **Pico de memória:** 76 MiB → 21 MiB sob carga local só em páginas HTML e no JS (20 conexões, 1 CPU, sem BigQuery).
- **Tempo até responder `/health`:** 0,50 s → 0,16 s (local).
- **Em produção (só a versão Go):** o pod da API ficou em 10 MiB durante 10 minutos, sem carga gerada (medido em `de0a7c2`; produção em `3014656` difere apenas em caminho de módulo Go, links e comentários).

---

## Dashboard (10 Páginas)

- **Início (`/`):** KPIs gerais, tabela de **Extremos e Recordes dos últimos 30 dias em SC**, **Sazonalidade via `mart_climate__seasonal`** e **Observabilidade do pipeline**.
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
├── ingest/         # CLI de ingestão Open-Meteo → BigQuery em Go 1.26 (concorrente + retry + testes -race)
├── pipeline/       # Dockerfile multi-stage (Go ingest + dbt-bigquery), run_pipeline.sh e profiles dbt
├── dbt/            # Modelos (staging, intermediate, marts), macros, seeds e testes de qualidade
├── api/            # Serving API em Go 1.26 (Chi + Huma v2, html/template + embed.FS, BigQuery SDK, testes -race)
├── web/            # Frontend TypeScript + Vite + ECharts (build em api/internal/web/static)
├── deploy/         # Templates de crontab, manifests k8s e runbooks de manutenção
├── docs/           # ADRs (docs/adr/), arquitetura (docs/steering/) e histórico de specs
└── .github/        # Workflows CI/CD (testes Go -race, dbt parse, build/push no GHCR) e Dependabot
```

---

## Como Executar Localmente (Docker-first)

Não é necessário instalar Go no host — `docker-compose.dev.yml` provê `golang:1.26-bookworm` com cache de módulos persistente (`go_pkg_cache`).

### 1. Credenciais GCP
Configure duas Service Accounts distintas (privilégio mínimo):
- **Pipeline (`GOOGLE_APPLICATION_CREDENTIALS_PIPELINE`):** `BigQuery Data Editor` + `BigQuery Job User`
- **API (`GOOGLE_APPLICATION_CREDENTIALS_API`):** `BigQuery Data Viewer` + `BigQuery Job User`

Salve as chaves JSON em `secrets/` (montada como `/app/secrets` nos containers) e crie os arquivos de ambiente, ambos ignorados pelo Git:
```bash
mkdir -p secrets
cp api/.env.example api/.env          # usado pela API (passo 3)
cp .env.prod.example .env.prod        # usado pelo pipeline (passo 4)
```
Em cada arquivo, preencha o projeto GCP e ajuste o nome da chave. O passo 2 não depende dessa configuração.

### 2. Testes Automatizados (sem credenciais GCP)
```bash
# Testes da ingestão Go (-race)
docker compose -f docker-compose.dev.yml run --rm go-dev sh -c "cd ingest && go test -v -race ./..."

# Testes da Serving API Go (-race, incluindo paridade de labels contra web/src/labels.ts)
docker compose -f docker-compose.dev.yml run --rm go-dev sh -c "cd api && go test -v -race ./..."
```

### 3. Build e Execução da Serving API
```bash
docker build -t weather-analytics-api:local -f Dockerfile .
docker run --rm --read-only -p 8000:8000 \
  --env-file api/.env \
  -v ./secrets:/app/secrets:ro \
  weather-analytics-api:local
```

### 4. Pipeline (Ingestão Go + dbt)
O build usa a mesma tag do `docker-compose.pipeline.yml`, para que o compose execute a imagem local em vez da publicada no GHCR. Esta execução grava no BigQuery do projeto configurado em `.env.prod`.
```bash
docker build -t ghcr.io/jeysel/weather-pipeline:latest -f pipeline/Dockerfile .
docker compose -f docker-compose.pipeline.yml run --rm weather-pipeline
```

---

## Licença

Código, modelos dbt e documentação sob licença **[MIT](LICENSE)**.  
Dados climáticos fornecidos pela [Open-Meteo](https://open-meteo.com/) sob [CC BY 4.0](https://open-meteo.com/en/licence).
