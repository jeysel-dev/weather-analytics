# Testes de dados dos endpoints

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [x] com pendências

Implementada **parcialmente** em 2026-12-12 (`caddb6f`).
- **Entregue:** inventário dos 33 endpoints contra o `/openapi.json`, cálculos em Go, erros 404 e 422,
  um caso de mart vazio e a estimativa por `DryRun` (`api/internal/bq/integration_test.go`, com a
  tag `bqintegration`).
- **Falta:** ver a seção Pendências.

## Pendências
- [ ] **PENDENTE:** Asserção de valores, e não só de status, em cada um dos 33 endpoints (REQ-1).
- [ ] **PENDENTE:** Teste de mart vazio em cada endpoint com data-âncora (REQ-2); hoje só `/temperatura/rankings` tem.
- [ ] **PENDENTE:** Comparação manual de resultados antes e depois contra o BigQuery (REQ-5, REQ-6 e REQ-8). **Bloqueia as specs 027 e 030.**
- [ ] **PENDENTE:** Decidir o limite de bytes (D1) e a credencial (D2) dessa comparação.

## Resumo
Criar testes que validem os dados devolvidos por `/api/v1/*`, para que as specs 027 a 032 possam
mudar consultas e marts sem alterar resultados em silêncio. **Pré-requisito dessas specs.**

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.
Esta seção descreve o estado **anterior** à implementação.

- **[V]** A Serving API foi migrada para Go 1.24 (`chi/v5` + `Huma v2` + `cloud.google.com/go/bigquery`, [[036-migracao-api-go]]).
- **[V]** Já existe cobertura unitária com `-race` em `api/internal/web/web_test.go`, `api/internal/labels/labels_test.go`, `api/internal/bq/client_test.go` e `api/internal/handlers/handlers_test.go` (chamando todos os 33 endpoints JSON em 13 domínios, além de `/openapi.json` e `/docs`), mas a maior parte dos subtestes de `TestAll13DomainsAndOpenAPI` ainda valida principalmente status `200`, e não todos os campos/cálculos de borda.
- **[V]** A suíte padrão (`go test -v -race ./...`) roda sem credencial do BigQuery e já executa em pull requests e pushes na `main` (`.github/workflows/build-and-push-api.yml`).
- **[V]** `MaxBytesBilled` já está implementado em `api/internal/bq/client.go` (padrão 1 GiB via `BIGQUERY_MAX_BYTES_BILLED`).
- **[V]** O dbt já testa os marts (unicidade, nulos, lacunas). Falta aprofundar asserções de valor na Camada 1 e criar a Camada 2 (comparação manual contra o BigQuery real).

## Requirements (EARS)

### Funcionais
- REQ-1: The system SHALL ter, para cada um dos 33 endpoints, ao menos um teste de caso normal que
  compare valores da resposta, e não só o status.
- REQ-2: WHEN o mart estiver vazio, the system SHALL devolver a resposta vazia definida no schema,
  com teste para cada endpoint que usa data-âncora.
- REQ-3: IF um parâmetro for inválido ou o município ou a macrorregião não existir, the system
  SHALL responder 422 ou 404, conforme o comportamento atual.
- REQ-4: The system SHALL testar os cálculos feitos em Go: `buildCidadeResumo` (`cidades.go`), o resumo de `comparativo.go`, o desvio de `dia-vs-historico` e os totais dos relatórios.
- REQ-5: WHEN uma consulta SQL for alterada, the system SHALL permitir comparar o resultado antigo
  e o novo contra o BigQuery, por comando manual.
- REQ-6: IF a comparação do REQ-5 encontrar diferença acima da tolerância, the system SHALL
  listar endpoint, parâmetros, linha e campo.

### Não-funcionais
- REQ-7: The system SHALL rodar a suíte padrão sem credencial, sem rede e sem custo no BigQuery.
- REQ-8: The system SHALL limitar cada consulta da camada manual com `MaxBytesBilled` e
  mostrar, antes de executar, a estimativa total obtida por `DryRun`.
- REQ-9: The system SHALL concluir a suíte padrão WITHIN 60 s no CI.

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| **Camada 1, sempre no CI:** injetar `bq.QueryRunner` simulado (`fakeBQ`) e conferir o JSON completo e os parâmetros enviados | Só testar status | Cobre formato, cálculos em Go e parâmetros, sem custo e com `-race` |
| **Camada 2, manual:** comparar respostas antes e depois no BigQuery real | Emulador ou DuckDB | O SQL usa `MAX_BY`, `STRUCT`, `COUNTIF` e `FORMAT_TIMESTAMP`; outro motor pode divergir |
| Camada 2 fora do CI | Credencial no CI | Evita custo e exposição de credencial |

**Limite da camada 1:** ela não prova que o SQL está correto, pois a resposta é simulada. Quem
altera SQL precisa também da camada 2.

**Isolamento dos testes em Go [V]:**
- Todos os handlers recebem a interface `bq.QueryRunner` via `handlers.NewService(runner)`, eliminando monkeypatching global.
- Cada teste instancia um novo `handlers.NewService(fakeBQ)` com seus próprios caches internos (`mesorregioes`, `cidades`, `hourlyCities`, `cidadesMeta`), garantindo isolamento completo sob `go test -race`.

**Snapshot da camada 2:** fixar parâmetros e data-âncora, guardar o JSON fora do git e comparar
com tolerância numérica. Os dados de origem são `FLOAT64`, então a última casa pode variar.

### Componentes afetados
- `api/internal/handlers/handlers_test.go` (e arquivos `*_test.go` por domínio) — asserções de valor, casos de mart vazio e teste de inventário contra `/openapi.json`.
- `api/cmd/bqdiff/` ou testes com build tag `//go:build bqintegration` — ferramenta manual da Camada 2 com `DryRun` + `MaxBytesBilled`.
- `docs/steering/weather-analytics.md` — como executar.

### Impacto em contratos
- **API e `web/src`:** nenhum. Este repositório não gera `api-types.ts`; os tipos são escritos à
  mão em `web/src/pages/`.
- **Consumidores externos:** nenhum.

## Critérios de aceite
- [x] Um teste de inventário compara as rotas `/api/v1/*` registradas com as cobertas e falha se
  faltar alguma.
- [x] `go test -v -race ./...` em `api/` passa sem variáveis do GCP e sem rede.
- [ ] Trocar de propósito um campo ou um cálculo em cada router faz algum teste falhar.
- [ ] A comparação manual de uma versão com ela mesma dá zero diferenças.
- [ ] A comparação manual mostra os bytes estimados e respeita o limite definido.

## Casos de borda
- Valores nulos em temperatura, chuva e anomalia → continuam nulos no JSON, não zero.
- Nome com apóstrofo ("Herval d'Oeste") → enviado como parâmetro, sem quebrar a consulta.
- Parâmetro repetido (`cidades=A&cidades=A`) → comportamento atual registrado em teste.

## Riscos
- Respostas simuladas podem divergir do mart real. A camada 2 compensa.
- Testes presos ao texto exato do SQL quebrariam a cada refatoração. Conferir parâmetros e
  resultado, não a string inteira.

## Dependências
- Nenhuma. **Bloqueia:** [[027-revisao-clustering]], [[028-mart-mesorregiao-dia]],
  [[029-mart-sazonal]], [[030-avaliacao-particao-mensal-hourly]],
  [[031-relatorio-cidade-grouping-sets]], [[032-readiness-bigquery]] e
  [[033-filtro-particao-relatorio-mensal]].

## Decisões e pendências
Situação conferida no código em 2026-12-12. "PENDENTE" indica que não há registro neste repositório. Ao
resolver um item, trocar "PENDENTE" pela resposta e a data.

### Decisões do responsável
| ID | Decisão | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | Qual o limite de bytes por execução da camada manual? | 1 GB no total | Camada 2 | **PENDENTE** |
| D2 | Qual credencial usar nela? | A conta de leitura da API, só em ambiente local | Camada 2 | **PENDENTE** |
| D3 | Rodar a suíte também em pull requests? | Sim, só a camada 1, que não usa credencial | Não bloqueia | **Resolvida (2026-12-12):** já ativo em `.github/workflows/build-and-push-api.yml` |

### Verificações
Nenhuma.

## Fora do escopo
- Testes de frontend e de navegador.
- Novos testes dbt, salvo os previstos nas outras specs.

## Referências de código
- `api/internal/bq/client.go` e `api/internal/bq/loader.go` — `QueryRunner`, `QueryInto`, `MaxDate`/`MinDate` e suporte a `NUMERIC`.
- `api/internal/handlers/` — os 13 domínios `/api/v1/*` e `handlers_test.go`.

## Ver também
- [[014-camada-referencia]] — caches e validação de município e macrorregião.
