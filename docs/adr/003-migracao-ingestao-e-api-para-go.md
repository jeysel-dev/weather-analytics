# ADR-003: Migração da Camada de Ingestão e da Serving API para Go 1.26

**Status:** Implantado em produção (2026-12-12). Imagem, memória, startup e vazão foram medidos em ambiente local; o consumo do pod foi medido em produção (ver [Medições](#medições-antes-vs-depois))  
**Data:** 2026-12-12  
**Toolchain:** Go 1.26 (migração implementada em Go 1.24 e atualizada para 1.26 em `caddb6f`)  
**Escopo:** `ingest/`, `api/`, `pipeline/`, `Dockerfile`, `deploy/k8s/api/`, `.github/workflows/`

---

## Contexto

O repositório mantinha duas camadas autorais em Python (`pipeline/ingest.py` e `api/` em FastAPI/Uvicorn/Pydantic) além do núcleo analítico em `dbt-bigquery` (`dbt/`). A Serving API usava `python:3.11-slim` + SDK Python do BigQuery + FastAPI para servir majoritariamente páginas HTML estáticas (esqueleto SSR) e queries SQL parametrizadas contra o BigQuery.

A motivação da migração é a **eficiência do Go**:

- menor uso de recursos (memória e tamanho de imagem);
- binário compilado estático, sem interpretador nem dependências de runtime;
- menor superfície de ataque: imagem distroless sem shell, execução non-root e `readOnlyRootFilesystem`;
- mais vazão por CPU.

---

## Decisões

### 1. Ingestão em Go 1.26 (`ingest/`) preservando `dbt-bigquery`
- Reescrita integral de `pipeline/ingest.py` em binário estático Go (`weather-ingest`, `CGO_ENABLED=0`), usando `net/http` concorrente com semáforo, retry exponencial (respeitando `Retry-After`) e SDK oficial `cloud.google.com/go/bigquery` (DML parametrizado + Load Job NDJSON com schema explícito).
- Integração via multi-stage (`golang:1.26-alpine` → imagem `dbt-bigquery`) no `pipeline/Dockerfile` e invocação direta de `/usr/local/bin/weather-ingest` em `pipeline/run_pipeline.sh`.
- O núcleo analítico em `dbt/` permanece 100% intacto.

### 2. Serving API em Go 1.26 (`api/`) com `chi/v5` + `Huma v2` + `embed.FS`
- Router HTTP `chi/v5` integrado ao `Huma v2` (`humachi`), preservando geração automática de OpenAPI 3.1 (`/openapi.json`) e documentação interativa (`/docs`) e 100% de paridade de contrato nos 13 domínios `/api/v1/*`.
- Acesso ao BigQuery via `cloud.google.com/go/bigquery` com queries parametrizadas (`@param`), structs tipadas com tags `bigquery:"..."`, `MaxBytesBilled` explícito e cache TTL thread-safe em memória para metadados de data e listas de referência.
- Templates SSR portados para `html/template` nativo e embarcados junto com o bundle Vite via `embed.FS` (fail-fast no boot se `.vite/manifest.json` estiver ausente, `Cache-Control: public, max-age=31536000, immutable` em `/static/api/assets/*` e redirects `308` preservando query string).
- Empacotamento multi-stage `node:22-slim` → `golang:1.26-alpine` (`CGO_ENABLED=0`) → `gcr.io/distroless/static-debian12` (`USER 1000:1000`, `readOnlyRootFilesystem: true`), com flag `-healthcheck` no próprio binário para `HEALTHCHECK` sem dependências externas.

---

## Medições (Antes vs. Depois)

Medido em **12/12/2026**, localmente, com as imagens publicadas no GHCR, 1 CPU e limite de 512 MiB; produção: `kubectl top`, sem carga gerada.

### Ambiente local

Imagens publicadas no GHCR pelo CI (Python `38fdf00`, Go `de0a7c2`), executadas na máquina de desenvolvimento com os mesmos limites (1 CPU, 512 MiB, sem swap). Não são os limites de produção. Sem credencial do BigQuery: **nenhum endpoint `/api/v1/*` foi medido**. MB = 10⁶ bytes; MiB = 2²⁰ bytes.

| Métrica | Antes (Python 3.11 / FastAPI) | Depois (Go 1.26 / distroless) | Variação |
|---|---|---|---|
| Imagem da API, descomprimida | 242,4 MB | 31,8 MB | −86,9% |
| Imagem da API, comprimida no registry | 81,71 MB | 10,99 MB | −86,6% |
| Memória ociosa, 30 s após subir (mediana de 3) | 60,1 MiB | 8,6 MiB | −85,6% |
| Pico de memória sob carga (páginas HTML e JS, 20 conexões; mediana de 3) | 75,6 MiB | 21,4 MiB | −71,7% |
| Startup até o primeiro 200 em `/health` (média de 5) | 0,503 s | 0,162 s | −67,8% |

Vazão com 20 conexões simultâneas, 20 s por endpoint (mediana de 3 rodadas). Com 1 CPU o servidor fica saturado, então o p95 inclui fila e não representa uma requisição isolada:

| Endpoint | req/s (antes → depois) | p95 em ms (antes → depois) |
|---|---|---|
| `/` | 3.134 → 9.178 | 14,57 → 2,67 |
| `/temperatura` | 3.474 → 11.118 | 14,52 → 2,33 |
| `/relatorio-cidade` | 3.371 → 12.734 | 15,77 → 2,06 |
| bundle JS principal (~1,21 MB) | 512 → 3.105 | 55,35 → 40,71 |

São páginas HTML e um arquivo estático; não representam o custo de servir dados do BigQuery.

### Produção (só a versão Go)

Sem carga gerada, o pod da API ficou em **10 MiB** durante 10 minutos (`kubectl top pod`, 21 amostras, 12/12/2026, versão `de0a7c2`, 1 réplica). O consumo da versão Python em produção **não foi medido** com método registrado, portanto não há comparação antes × depois em produção.

**Equivalência de versão (`de0a7c2` medido × `3014656` em produção):** após a transferência do repositório para `jeysel/weather-analytics` (12/12/2026), produção passou a rodar `3014656` em vez do `de0a7c2` medido acima. O diff entre os dois SHAs altera apenas o caminho de módulo/imports Go, links e comentários — nenhuma dependência, `Dockerfile`, lógica da API ou limite de recurso mudou (+129 bytes na imagem comprimida no GHCR). Os resultados acima permanecem válidos para a versão em produção.

Configuração do pod (valores declarados, **não** consumo): antes, requests de 50m/128Mi e limits de 250m/256Mi; depois, requests de 25m/32Mi e limits de 200m/64Mi.

---

## Consequências

- **Positivas:** imagem e consumo de memória menores e mais vazão por CPU nas condições medidas acima; menor superfície de ataque (`distroless` sem shell, non-root e `readOnlyRootFilesystem: true`); paridade total de contratos validada por `go test -v -race ./...` (incluindo paridade de labels contra `web/src/labels.ts`).
- **Trade-offs:** ambiente de desenvolvimento da API e ingestão passa a usar Docker-first com `golang:1.26-bookworm` (`docker-compose.dev.yml`) para manter zero dependência de toolchain no host; a imagem do pipeline continua baseada em Python exclusivamente por causa do `dbt-bigquery`.

---

## Referências
- `docs/specs/035-migracao-ingestao-go/spec.md`
- `docs/specs/036-migracao-api-go/spec.md`
