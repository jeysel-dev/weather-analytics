# dbt — Transformações no BigQuery

Projeto dbt que transforma os dados brutos da Open-Meteo, gravados em `weather_raw` pelo
[`ingest/`](../ingest/), nas tabelas analíticas lidas pela Serving API. O único warehouse é o
**BigQuery**.

- **Versões:** `dbt-core` 1.12.8 e `dbt-bigquery` 1.9.1. O adaptador é fixado em
  [`pipeline/requirements.txt`](../pipeline/requirements.txt).
- **Execução:** na imagem do pipeline ([`pipeline/Dockerfile`](../pipeline/Dockerfile)), uma vez
  por dia, por [`pipeline/run_pipeline.sh`](../pipeline/run_pipeline.sh).
- **Perfil:** [`pipeline/dbt_profiles.yml.example`](../pipeline/dbt_profiles.yml.example), copiado
  para dentro da imagem; os valores vêm de variáveis de ambiente.

> **Nunca use `--full-refresh` em `mart_climate__daily_facts` ou `mart_climate__hourly_facts`.**
> As duas são incrementais e acumulam o histórico. Uma reconstrução completa já apagou dados em
> produção, recuperados por time travel. A origem horária expira em 450 dias.

## Estrutura

```text
dbt/
├── dbt_project.yml        # Configuração, vars (limiares de alerta) e schemas por camada
├── packages.yml           # dbt_utils, dbt_date, dbt_expectations, audit_helper
├── package-lock.yml       # Versões resolvidas dos pacotes
├── models/
│   ├── staging/           # sources.yml, stg_weather__daily, stg_weather__hourly, schema/
│   ├── intermediate/      # int_weather__daily_enriched, schema/
│   └── marts/             # 5 marts mart_climate__*, dim_datas, schema/
├── seeds/                 # locations.csv (295 municípios de SC) e schema/
├── macros/                # generate_schema_name, wmo_code_to_label e outras
└── tests/                 # 5 testes singulares
```

## Executar localmente

Pré-requisito: `secrets/` e `.env.prod` configurados conforme o passo 1 do
[README principal](../README.md#como-executar-localmente-docker-first). Todos os comandos rodam na
raiz do repositório.

> Os comandos `build`, `run`, `seed` e `test` **gravam no projeto GCP definido em `.env.prod`**. Os
> testes também gravam, porque `store_failures` está ativo.

```bash
# A imagem contém uma cópia de dbt/: refaça o build depois de alterar modelos
docker build -t ghcr.io/jeysel-dev/weather-pipeline:latest -f pipeline/Dockerfile .

# Atalho para executar o dbt no container
dbtw() {
  docker compose -f docker-compose.pipeline.yml run --rm \
    -e DBT_PROJECT_DIR=/app/dbt -e DBT_PROFILES_DIR=/app/pipeline \
    weather-pipeline dbt "$@"
}

dbtw parse                                  # valida refs, Jinja e YAML, sem acessar o BigQuery
dbtw debug                                  # testa credenciais e conexão
dbtw source freshness                       # verifica o SLA das origens
dbtw build                                  # seed + run + test, em ordem de DAG
dbtw build --select mart_climate__alerts    # um único modelo e seus testes
dbtw test --select staging                  # testes de uma camada
```

Para abrir a documentação do dbt em <http://localhost:8080>:

```bash
docker compose -f docker-compose.pipeline.yml run --rm -p 8080:8080 \
  -e DBT_PROJECT_DIR=/app/dbt -e DBT_PROFILES_DIR=/app/pipeline \
  weather-pipeline sh -c "dbt docs generate && dbt docs serve --host 0.0.0.0 --port 8080 --no-browser"
```

O CI roda `dbt parse` em cada pull request que altera `dbt/`, sem credenciais
([`build-and-push.yml`](../.github/workflows/build-and-push.yml)).

## Modelos

| Modelo | Camada | Lê de | Materialização | Granularidade |
|---|---|---|---|---|
| `stg_weather__daily` | staging | `weather_raw.open_meteo_daily` | `view` | município × dia |
| `stg_weather__hourly` | staging | `weather_raw.open_meteo_hourly` | `view` | município × hora |
| `int_weather__daily_enriched` | intermediate | `stg_weather__daily`, `locations` | `view` | município × dia |
| `mart_climate__daily_facts` | marts | `int_weather__daily_enriched` | `incremental` (`merge`) | município × dia |
| `mart_climate__hourly_facts` | marts | `stg_weather__hourly`, `locations` | `incremental` (`merge`) | município × hora |
| `mart_climate__alerts` | marts | `mart_climate__daily_facts` | `table` | município × dia × tipo de alerta |
| `mart_climate__mesoregion_daily` | marts | `mart_climate__daily_facts` | `table` | macrorregião × dia |
| `mart_climate__seasonal` | marts | `mart_climate__daily_facts`, `dim_datas` | `table` | estação do ano (até 4 linhas) |
| `dim_datas` | marts | pacote `dbt_date` | `table` | dia (2024-01-01 a 2030-12-31) |

Partições, clusters e otimizações estão no
[README principal](../README.md#modelagem-dbt--qualidade-de-dados).

### Janela das cargas incrementais

| Mart | Reprocessa a cada carga | Limite do `merge` no destino |
|---|---|---|
| `mart_climate__daily_facts` | 35 dias antes da última data | 90 dias |
| `mart_climate__hourly_facts` | 4 dias antes da última observação | 30 dias |

Mudanças em `seeds/locations.csv` **não** corrigem o histórico fora dessa janela. Para a coluna
`mesoregion`, siga [`deploy/reconcile_mesoregion.sql`](../deploy/reconcile_mesoregion.sql).

### Colunas-chave

| Coluna | Descrição |
|---|---|
| `location_id` | Identificador do município, em ASCII minúsculo (ex.: `florianopolis`) |
| `city_name` | Nome oficial do município |
| `mesoregion` | Uma das 8 macrorregiões de SC (SAS/FECAM). O nome é histórico: não é a mesorregião do IBGE |
| `region` | Região do Brasil (sempre `Sul`) |
| `year_month` | Mês no formato `YYYY-MM` |
| `surrogate_key` | Hash da granularidade, usado como chave do `merge` nas tabelas fato |

### Limiares de alerta

Definidos em `vars`, no [`dbt_project.yml`](dbt_project.yml). A severidade é calculada em
[`mart_climate__alerts.sql`](models/marts/mart_climate__alerts.sql).

| `alert_type` | Condição |
|---|---|
| `extreme_heat` | máxima acima de 40 °C |
| `frost` | mínima abaixo de 0 °C |
| `heavy_rain` | chuva acima de 80 mm no dia |
| `high_winds` | vento acima de 90 km/h |
| `extreme_uv` | índice UV a partir de 11 |
| `heat_anomaly` | mais de 5 °C acima da média de 30 dias |
| `cold_anomaly` | mais de 5 °C abaixo da média de 30 dias |
| `precip_anomaly` | mais de 40 mm acima da média de 30 dias |

## Testes

- **Genéricos**, nos arquivos `schema/*.yml` e em `sources.yml`: chaves únicas e não nulas, valores
  aceitos em classes e tipos, e faixas físicas para temperatura, umidade, chuva, UV e horas de luz.
- **Singulares**, em `tests/`:

| Arquivo | O que verifica |
|---|---|
| `test_temp_min_less_than_max` | mínima nunca maior que a máxima |
| `test_no_date_gaps_per_location` | nenhum dia faltando nos últimos 30 dias |
| `test_unique_daily_facts_pk` | unicidade de `location_id` + `date` |
| `test_alerts_have_valid_location` | todo alerta tem município no seed |
| `test_raw_data_freshness` | todos os municípios com carga nas últimas 25 horas |

As linhas reprovadas ficam no dataset `dbt_test_failures` (`store_failures`).

## Linhagem

```text
weather_raw.open_meteo_daily ──► stg_weather__daily ──► int_weather__daily_enriched
                                                                    │
seeds.locations ─────────────────────────────────────────────►──────┤
                                                                    ▼
                                                        mart_climate__daily_facts
                                                                    │
                          ┌─────────────────────────────────────────┼──────────────────────┐
                          ▼                                         ▼                      ▼
                mart_climate__alerts            mart_climate__mesoregion_daily   mart_climate__seasonal
                                                                                           ▲
dbt_date ──► dim_datas ────────────────────────────────────────────────────────────────────┘

weather_raw.open_meteo_hourly ──► stg_weather__hourly ──► mart_climate__hourly_facts ◄── seeds.locations
```
