# Migração da Camada de Serving/SSR (`api/`) para Go 1.24

## Tipo
[ ] Nova feature  [ ] Melhoria  [ ] Bug fix  [x] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado

Migração feita em Go 1.24 (`a66e37c`) e atualizada para Go 1.26 em `caddb6f`. O texto abaixo
preserva as versões da época.

## Resumo
Reescreve a camada de serving/SSR (`api/`, anteriormente em FastAPI/Python) para Go 1.24 usando `chi/v5`, `Huma v2` (`humachi`), `cloud.google.com/go/bigquery` e `html/template` com `embed.FS`, empacotada em imagem `gcr.io/distroless/static-debian12` mantendo 100% de compatibilidade de contrato com o frontend Vite (`web/`).

## Requirements (EARS)

### Funcionais
- WHEN a aplicação sobe, THE system SHALL carregar o manifest do Vite em `static/.vite/manifest.json` (via `embed.FS` ou diretório configurado), resolver `src/main.ts` e seus arquivos CSS com hash e falhar explicitamente (fail-fast) caso o manifest esteja ausente ou inválido.
- WHEN qualquer uma das 10 rotas de página definidas na estrutura central `Pages` (`/`, `/temperatura`, `/precipitacao`, `/alertas`, `/horario`, `/cidades`, `/comparativo`, `/relatorio-cidade`, `/relatorio-mensal`, `/relatorio-macrorregiao`) recebe `GET`, THE system SHALL responder `200 OK` com `text/html; charset=utf-8` renderizando `layout.html`, a barra de navegação gerada a partir de `Menu` (incluindo o submenu `Relatórios`), `data-page="<page_id>"`, ícones SVG inline e os assets do manifest Vite sem consultar o BigQuery.
- WHEN uma URL legada (`/Temperatura`, `/Precipitacao`, `/Alertas`, `/Cidades`, `/Comparativo`, `/Relatorio_por_Cidade`, `/Horario`) ou de relatório consolidado (`/relatorio-extremos`, `/relatorio-chuva-acumulada`, `/relatorio-horario`) recebe `GET`, THE system SHALL responder `308 Permanent Redirect` preservando integralmente a query string original.
- WHEN `/static/api/*` recebe `GET`, THE system SHALL servir os arquivos estáticos gerados pelo Vite (incluindo `sc-municipios.geojson`), aplicando `Cache-Control: public, max-age=31536000, immutable` para assets com hash sob `/static/api/assets/`.
- WHEN `/health` recebe `GET`, THE system SHALL responder `200 OK` com `{"status":"ok"}` sem depender de credenciais ou conexão com o BigQuery.
- WHEN o binário é invocado com a flag `-healthcheck`, THE system SHALL consultar `http://127.0.0.1:8000/health` (ou porta configurada) e encerrar com código `0` em caso de `200 OK` ou `1` caso contrário, viabilizando `HEALTHCHECK` em imagem `distroless`.
- WHEN `/openapi.json` ou `/docs` recebe `GET`, THE system SHALL servir a especificação OpenAPI 3.1 e a interface de documentação geradas automaticamente pelo `Huma v2`.
- WHEN qualquer um dos 13 domínios de API sob `/api/v1/*` recebe `GET` (`temperatura`, `precipitacao`, `alertas`, `horario`, `cidades`, `comparativo`, `relatorio-cidade`, `relatorio-mensal`, `relatorio-macrorregiao`, `relatorio-extremos`, `relatorio-chuva-acumulada`, `relatorio-horario`, `ref`), THE system SHALL validar parâmetros de query, executar SQL parametrizado (`@param`) no BigQuery com `MaximumBytesBilled` explícito e devolver exatamente o mesmo contrato JSON esperado por `web/`.
- WHEN `MaxDate` ou `MinDate` ou listas de referência são consultadas, THE system SHALL utilizar cache em memória thread-safe com TTL configurável (`BIGQUERY_META_TTL_SECONDS`, padrão `300s`).
- WHEN enums climáticos são traduzidos no backend (`AlertTypePT`, `SeverityPT`, `ClassLabelsPT`), THE system SHALL manter paridade exata chave → valor com `web/src/labels.ts`, verificada automaticamente por teste unitário.

### Não-funcionais
- The system SHALL empacotar a API em build multi-stage `node:22-slim` → `golang:1.24-alpine` (`CGO_ENABLED=0`) → `gcr.io/distroless/static-debian12` rodando como `USER 1000:1000` e compatível com `readOnlyRootFilesystem: true`.
- The system SHALL passar toda a suíte de testes (`test_health`, `test_pages`, `test_legacy_redirects`, `test_labels_parity` e os 13 domínios `/api/v1/*`) via `go test -v -race ./...` em container Docker sem credenciais GCP.
- The system SHALL reduzir significativamente o tamanho da imagem Docker e o consumo de memória RSS em comparação à implementação FastAPI/Python, com valores medidos registrados em ADR.

## Design

### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| `chi/v5` + `Huma v2` (`humachi`) | `net/http` puro ou `gin` | Gera OpenAPI 3.1 (`/openapi.json`) e `/docs` automaticamente a partir das structs tipadas de entrada/saída, com validação declarativa equivalente ao FastAPI/Pydantic. |
| `html/template` nativo + `embed.FS` | Servir templates do disco em runtime | Elimina I/O de disco no container `distroless`, compatível com `readOnlyRootFilesystem: true`, sem dependências externas. |
| `cloud.google.com/go/bigquery` com interface `QueryRunner` | Chamar `*bigquery.Client` direto nos handlers | Permite testar todos os 13 domínios com fakes/stubs determinísticos sob `-race` sem tocar o BigQuery real. |
| Flag `-healthcheck` no próprio binário | `curl` ou `wget` no container | `gcr.io/distroless/static-debian12` não inclui shell nem utilitários externos; o próprio binário mantém o `HEALTHCHECK` funcional. |
| `MaximumBytesBilled` explícito nas queries BigQuery | Sem teto de bytes | Proteção contra scans acidentais de alto custo (configurável por env `BIGQUERY_MAX_BYTES_BILLED`, padrão 1 GiB). |

### Componentes afetados
- `api/go.mod`, `api/go.sum` — módulo Go 1.24 da Serving API.
- `api/cmd/server/main.go` — entrypoint HTTP + flag `-healthcheck` + graceful shutdown.
- `api/internal/config/` — leitura de variáveis de ambiente (`GCP_PROJECT_ID`, `BIGQUERY_*`, `GOOGLE_APPLICATION_CREDENTIALS_API`, `PORT`).
- `api/internal/bq/` — cliente BigQuery singleton, queries parametrizadas, `MaximumBytesBilled`, cache TTL thread-safe (`MaxDate`, `MinDate`, listas de referência).
- `api/internal/labels/` — dicionários canônicos `AlertTypePT`, `SeverityPT`, `ClassLabelsPT` + teste de paridade contra `../web/src/labels.ts`.
- `api/internal/web/` — estrutura central `Pages`/`MenuGroup`, manifest Vite fail-fast, templates `html/template` + `embed.FS`, handlers de páginas, redirects `308` e assets estáticos com `Cache-Control: immutable`.
- `api/internal/handlers/` — registro dos 13 domínios `/api/v1/*` no Huma v2 com structs de request/response e testes unitários.
- `web/vite.config.ts` — ajuste de `outDir` (quando necessário no cutover) ou manutenção compatível com o embed em Go.
- `Dockerfile` — multi-stage `node:22-slim` → `golang:1.24-alpine` → `gcr.io/distroless/static-debian12`.
- `deploy/k8s/api/base/deployment.yaml` — remoção de `PYTHONDONTWRITEBYTECODE` e ajuste de requests/limits de memória conforme medição real.
- `.github/workflows/build-and-push-api.yml` — migração do job `test` para `go test -v -race ./...`.

## Casos de borda
- Manifest do Vite ausente ou sem chave `"src/main.ts"` → erro imediato no boot (nunca sobe servindo HTML quebrado).
- Colunas `NUMERIC`/`BIGQUERY` ou valores `NULL` em agregações (`AVG`, `MAX`, `MIN`) → tipos `bigquery.NullFloat64` / `bigquery.NullInt64` / `bigquery.NullString` / `*big.Rat` convertidos corretamente para JSON (`float64` ou `null`, nunca erro de scan).
- Nomes de municípios com apóstrofo (ex.: `"Herval d'Oeste"`) → sempre enviados via `@param` parametrizado no BigQuery, nunca interpolados em SQL.
- Redirects com query string vazia vs. preenchida → sem `?` sobrando quando vazia; query string preservada integralmente quando presente.
- Slices vazios em respostas JSON → serializar como `[]` (nunca `null`) para manter paridade estrita com FastAPI/Pydantic e evitar erros em `.map()`/`.length` no TypeScript.

## Fora do escopo
- Mudanças visuais ou refatoração do código TypeScript em `web/src/` (exceto eventual ajuste mínimo de caminho de saída do Vite no cutover).
- Alterações no projeto `dbt/`.
- Alteração de domínios, Ingress ou segredos do cluster.

## Referências de código
- `api/app/main.py` — definição atual de `PAGES`, `MENU`, redirects e `/health`.
- `api/app/utils/bigquery.py` — helpers BigQuery e cache TTL atuais.
- `api/app/utils/labels.py` — traduções canônicas atuais.
- `api/app/routers/` e `api/app/schemas/` — contratos dos 13 domínios `/api/v1/*`.
- `api/app/templates/` — templates HTML atuais a portar para `html/template`.
- `web/src/labels.ts` — fonte de paridade de labels no frontend.

## Ver também
- [[035-migracao-ingestao-go]] — Fase 1: migração do CLI de ingestão para Go 1.24.
- `docs/adr/003-migracao-ingestao-e-api-para-go.md` — comparativo de tamanho de imagem e memória.
