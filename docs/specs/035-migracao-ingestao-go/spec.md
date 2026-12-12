# Migração da Camada de Ingestão para Go 1.24 (`ingest/`)

## Tipo
[ ] Nova feature  [ ] Melhoria  [ ] Bug fix  [x] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado

Migração feita em Go 1.24 (`a66e37c`) e atualizada para Go 1.26 em `caddb6f`. O texto abaixo
preserva as versões da época.

## Resumo
Reescreve `pipeline/ingest.py` em um binário estático Go 1.24 (`ingest/`) usando `net/http` concorrente com retry exponencial e SDK oficial `cloud.google.com/go/bigquery`, integrado via multi-stage no `pipeline/Dockerfile` e acionado por `pipeline/run_pipeline.sh`, preservando integralmente o núcleo analítico em `dbt-bigquery`.

## Requirements (EARS)

### Funcionais
- WHEN o CLI `weather-ingest` é executado sem flags de data, THE system SHALL coletar o intervalo `[hoje - days, hoje]` (com `--days=2` por padrão) no fuso local/UTC consistente com o comportamento atual.
- WHEN `--start YYYY-MM-DD` e `--end YYYY-MM-DD` são informados, THE system SHALL coletar exatamente o intervalo fechado `[start, end]` para backfill.
- WHEN o CLI inicia a coleta, THE system SHALL carregar os municípios a partir do CSV definido em `LOCATIONS_CSV`, ou `/app/dbt/seeds/locations.csv`, ou `../dbt/seeds/locations.csv`, nesta ordem de precedência.
- WHEN a lista de municípios é carregada, THE system SHALL dividir as localidades em lotes de tamanho `OPEN_METEO_BATCH_SIZE` (padrão `50`, mínimo `1`) e buscar `/v1/forecast` na API Open-Meteo com concorrência controlada (goroutines + semáforo) e retry exponencial para erros transitórios (`429`, `500`, `502`, `503`, `504` e falhas de rede), respeitando o cabeçalho `Retry-After` quando presente.
- WHEN a Open-Meteo retorna um único objeto JSON (lote de 1 município) ou um array JSON (lote de 2+ municípios), THE system SHALL normalizar ambos para uma lista ordenada correspondente ao lote e retornar erro explícito caso o número de itens divirja do tamanho do lote.
- WHEN os payloads horários e diários são achatados (flatten), THE system SHALL normalizar timestamps `"YYYY-MM-DDTHH:MM"` para `"YYYY-MM-DD HH:MM:00"` (compatível com `TIMESTAMP` do BigQuery) e preencher `_extracted_at` em UTC RFC3339.
- IF a taxa de falha de municípios exceder `INGEST_MAX_FAILURE_RATE` (padrão `0.10`) OR nenhum registro diário for coletado, THEN THE system SHALL abortar com código de saída diferente de zero ANTES de inicializar escrita ou deletar dados no BigQuery.
- WHEN a coleta é validada abaixo do limite de falhas, THE system SHALL garantir a existência do dataset (`BIGQUERY_RAW_DATASET`, padrão `weather_raw`, na `BIGQUERY_LOCATION`, padrão `southamerica-east1`) e das tabelas `open_meteo_daily` (particionada por dia em `date`, clusterizada por `location_id`, sem expiração) e `open_meteo_hourly` (particionada por dia em `timestamp`, clusterizada por `location_id`, expiração de 450 dias).
- WHEN as tabelas estão prontas, THE system SHALL executar `DELETE` parametrizado (`@start_date`/`@end_date` e `@start_ts`/`@end_ts`) apenas para a janela coletada e carregar os registros via BigQuery Load Job (NDJSON, `WriteAppend`, schema explícito) em `open_meteo_daily` e `open_meteo_hourly`.
- IF `GCP_PROJECT_ID` ou `GOOGLE_APPLICATION_CREDENTIALS_PIPELINE` não estiverem definidos no momento da execução/escrita no BigQuery, THEN THE system SHALL registrar erro claro e encerrar com código de saída `1`.

### Não-funcionais
- The system SHALL compilar como binário estático (`CGO_ENABLED=0`) com Go 1.24 em ambiente Docker-first (`golang:1.24-bookworm` em dev/test, `golang:1.24-alpine` no builder do `pipeline/Dockerfile`).
- The system SHALL passar toda a suíte de testes unitários com `go test -v -race ./...` sem acesso à rede externa nem credenciais GCP.
- The system SHALL manter o `dbt-bigquery` intacto no stage final do `pipeline/Dockerfile`, removendo apenas as dependências exclusivas de `ingest.py` (`requests`, `google-cloud-bigquery` standalone quando não exigido pelo dbt) e substituindo `python /app/pipeline/ingest.py` por `/usr/local/bin/weather-ingest` em `pipeline/run_pipeline.sh`.

## Design

### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| Módulo Go independente em `ingest/` | Colocar no mesmo `go.mod` de `api/` | Separa completamente dependências e ciclo de build da imagem de pipeline (`pipeline/Dockerfile`) e da imagem da API (`Dockerfile`). |
| Concorrência limitada (ex.: 4 workers via semáforo) + retry com backoff exponencial | Loop sequencial puro | Reduz latência de coleta dos ~6 lotes sem estourar rate limit da Open-Meteo; determinístico e livre de race conditions. |
| Load Job via `bigquery.NewReaderSource` (NDJSON em memória) com schema explícito | Streaming insert (`Inserter`) | Preserva semântica exata de `load_table_from_json` (free tier / batch load sem custo de streaming e sem buffer de streaming que bloqueia `DELETE` imediato). |
| Interface `Store` para BigQuery | Acoplar `run()` direto ao `*bigquery.Client` | Permite testar o fluxo completo (inclusive abort antes do `DELETE`) com doubles em memória e `-race`. |

### Componentes afetados
- `ingest/go.mod`, `ingest/go.sum` — módulo Go 1.24 do CLI de ingestão.
- `ingest/cmd/ingest/main.go` — parsing de flags (`--days`, `--start`, `--end`) e entrypoint.
- `ingest/internal/ingest/` — carregamento de CSV, chunking, cliente HTTP Open-Meteo com retry, flatten daily/hourly, interface e implementação BigQuery, orquestração `Run`.
- `ingest/internal/ingest/*_test.go` — testes unitários portando 100% de `pipeline/tests/test_ingest.py` + cenários de concorrência, retry e limites de falha.
- `pipeline/Dockerfile` — build multi-stage com `golang:1.24-alpine` copiando `/usr/local/bin/weather-ingest` para a imagem do pipeline dbt.
- `pipeline/run_pipeline.sh` — invoca `/usr/local/bin/weather-ingest` no passo 1/3.
- `docker-compose.dev.yml` — ambiente Docker-first com `golang:1.24-bookworm` e volume `go_pkg_cache`.
- `.github/workflows/build-and-push.yml` — job de testes Go (`go test -v -race ./...` em `ingest/`), mantendo `dbt parse`.

## Casos de borda
- Lote com 1 único município → Open-Meteo retorna objeto JSON `{...}` em vez de array `[{...}]`; normalizar para slice de tamanho 1.
- Resposta da Open-Meteo com tamanho divergente do lote → tratar lote como erro e contabilizar `len(batch)` falhas.
- Valores nulos ou ausentes nos arrays horários/diários (ex.: `visibility`, `uv_index_max`, `sunrise`) → ponteiros `*float64` / `*int64` / `*string` serializando como `null` no NDJSON sem panic de índice fora dos limites.
- HTTP `429` com header `Retry-After` → respeitar tempo de espera antes de tentar novamente (até 3 retries).
- Falha total ou parcial acima de `INGEST_MAX_FAILURE_RATE` → retornar erro e não chamar `EnsureDataset`, `EnsureTable`, `DeleteWindow` ou `InsertRows`.

## Fora do escopo
- Alteração de modelos, seeds, testes ou versão do `dbt-bigquery` (`dbt/`).
- Alteração de schemas das tabelas `weather_raw.open_meteo_daily` e `weather_raw.open_meteo_hourly`.
- Migração da camada de serving/SSR (`api/`), coberta pela spec 036.

## Referências de código
- `pipeline/ingest.py` — implementação Python original a ser substituída.
- `pipeline/tests/test_ingest.py` — cobertura unitária original a ser portada e expandida.
- `pipeline/Dockerfile` — empacotamento atual do pipeline.
- `pipeline/run_pipeline.sh` — script de orquestração diária do pipeline.

## Ver também
- [[036-migracao-api-go]] — Fase 2: migração da camada de serving/SSR para Go 1.24.
