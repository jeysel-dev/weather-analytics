# ADR-001: Hardening da Ingestão Open-Meteo e Modelagem dbt no BigQuery

**Status:** Implementado  
**Data:** 2026-12-05  
**Escopo:** `pipeline/`, `dbt/`, `.github/workflows/build-and-push.yml`  
**Atualização:** a ingestão em Python (`pipeline/ingest.py`) foi substituída por `ingest/`, em Go, na [ADR-003](003-migracao-ingestao-e-api-para-go.md). As decisões abaixo continuam valendo.

---

## Contexto

Uma revisão técnica do pipeline de dados identificou cinco fragilidades na ingestão e na camada de transformação dbt que afetavam confiabilidade, acurácia analítica e custo no BigQuery:

1. **Risco de perda de dados na ingestão:** `pipeline/ingest.py` executava `DELETE` na janela alvo do BigQuery *antes* de consultar a API Open-Meteo. Uma falha de rede deixava `weather_raw` sem os dias daquela janela.
2. **Ingestão sequencial sem retry:** 295 requisições HTTP individuais sem `Session` nem backoff exponencial aumentavam latência e exposição a erros transitórios (`429`/`5xx`).
3. **Full scan na tabela destino em `MERGE` incremental:** `mart_climate__daily_facts` e `mart_climate__hourly_facts` usavam `incremental_strategy='merge'` sem `incremental_predicates`, obrigando o BigQuery a varrer toda a tabela histórica a cada execução diária.
4. **Perda de eventos simultâneos em `mart_climate__alerts`:** um único `CASE WHEN` por `(location_id, date)` descartava alertas secundários no mesmo dia (ex.: chuva intensa + rajadas de vento acima de 90 km/h registravam apenas chuva), além de classificar geada e vendaval como severidade `low` e ignorar as `vars` de limiares já definidas em `dbt_project.yml`.
5. **Orquestração do container:** `dbt deps` rodava em runtime a cada cron e `dbt test` executava apenas após `dbt run` já ter materializado os marts, sem acionar `dbt source freshness`.

---

## Decisões

### 1. Ingestão em lotes (batching), retry e ordem *fetch → replace*
- Agrupar os 295 municípios em lotes de 50 coordenadas por requisição (suporte nativo da API Open-Meteo a listas separadas por vírgula), reduzindo de 295 para 6 chamadas HTTP.
- Usar `requests.Session` com `urllib3.Retry` (3 tentativas, backoff exponencial em `429`/`5xx`).
- Coletar e validar os dados **antes** de executar `delete_window()` e `insert_rows()`. Se a taxa de falha superar 10% (ou não houver registros), o job aborta sem apagar dados existentes no BigQuery.

### 2. Otimização de custo incremental com `incremental_predicates`
- **Alternativa descartada:** trocar `mart_climate__daily_facts` para `insert_overwrite` na partição atual (`granularity: month`). Como `weather_raw` pode conter apenas uma janela recente, sobrescrever a partição mensal apagaria dias anteriores do mesmo mês.
- **Decisão:** manter `incremental_strategy='merge'` com `incremental_predicates` limitando a varredura da tabela destino aos últimos 90 dias (`daily_facts`) e 30 dias (`hourly_facts`). Isso preserva 100% do histórico sem exigir `--full-refresh` e evita full scan no BigQuery.

### 3. Rolling 30 dias por dias calendário (`RANGE`)
- Em `int_weather__daily_enriched`, substituir `rows between 29 preceding and current row` por `order by unix_date(d.date) range between 29 preceding and current row`, garantindo janela real de 30 dias calendário mesmo na presença de lacunas.

### 4. `mart_climate__alerts` multi-evento, parametrizado e particionado
- Refatorar o modelo para gerar **1 linha por `(location_id, date, alert_type)`** via `UNNEST` em scan único de `mart_climate__daily_facts`, com `surrogate_key` composta por `['location_id', 'date', 'alert_type']`.
- Ler todos os limiares das `vars` de `dbt_project.yml`.
- Revisar a matriz de severidade (`critical`/`high`/`medium`/`low`) por tipo de evento, dando severidade compatível a vendavais (`high`/`critical`) e geadas (`medium`/`high`).
- Adicionar `partition_by` mensal e `cluster_by = ['severity', 'alert_type', 'mesoregion']`.

### 5. `dbt build` + `dbt deps` no build da imagem + testes no CI
- Executar `dbt deps` durante o `docker build` (`pipeline/Dockerfile`).
- Substituir `dbt seed && dbt run && dbt test` por `dbt source freshness` + `dbt build` em `pipeline/run_pipeline.sh`, impedindo que falhas em `staging` avancem para os `marts`.
- Adicionar testes unitários para a lógica de ingestão (`pipeline/tests/test_ingest.py`) e executá-los no workflow `.github/workflows/build-and-push.yml`.

---

## Consequências

- **Confiabilidade:** falhas na Open-Meteo não apagam mais dados já gravados em `weather_raw`.
- **Performance:** tempo de coleta cai de ~295 round-trips HTTP para 6 requisições em lote.
- **Acurácia analítica:** dias com múltiplos eventos extremos passam a ser contabilizados corretamente em `/alertas` e `/cidades` (compatível com o contrato atual da API).
- **Custo no BigQuery:** redução direta de bytes varridos nos `MERGE` diários e nas consultas filtradas em `mart_climate__alerts`.
