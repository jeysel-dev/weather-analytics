# ADR-003: Migração da Camada de Ingestão e da Serving API para Go 1.26

**Status:** Implementado  
**Data:** 2026-12-12  
**Toolchain:** Go 1.26 (migração implementada em Go 1.24 e atualizada para 1.26 em `caddb6f`)  
**Escopo:** `ingest/`, `api/`, `pipeline/`, `Dockerfile`, `deploy/k8s/api/`, `.github/workflows/`

---

## Contexto

O repositório mantinha duas camadas autorais em Python (`pipeline/ingest.py` e `api/` em FastAPI/Uvicorn/Pydantic) além do núcleo analítico em `dbt-bigquery` (`dbt/`). A imagem da Serving API baseada em `python:3.11-slim` + SDK Python do BigQuery + FastAPI ocupava **347 MB** e exigia requests/limits de **128Mi / 256Mi** de memória em Kubernetes para servir majoritariamente páginas HTML estáticas (esqueleto SSR) e queries SQL parametrizadas contra o BigQuery.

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

## Medições reais (Antes vs. Depois)

Medições obtidas localmente com Docker (mesmo contexto de build e mesmo frontend Vite):

| Métrica | Antes (FastAPI / Python 3.11) | Depois (Go 1.26 / distroless) | Variação |
|---------|-------------------------------|-------------------------------|----------|
| Tamanho da imagem Docker da API | **347 MB** (`weather-analytics-api:local`) | **40.8 MB** (`weather-analytics-api:go-local`) | **−88.2%** (8,5× menor) |
| Uso de memória em execução (`docker stats` / `kubectl top pod`) | **86 MiB** em produção (limits K8s: `128Mi/256Mi`) | **11,26 MiB** local / **5–8 MiB** no k3s (limits K8s: `32Mi/64Mi`) | **~10× menor** |
| Superfície de runtime da API | `python:3.11-slim` + shell + pip + libs C | `gcr.io/distroless/static-debian12` (binário estático único, Go 1.26, 0 alertas Dependabot) | Zero shell / zero interpretador |

Medições feitas na migração (2026-12-12). Após as atualizações de dependências do mesmo dia, a imagem da API passou a **45,1 MB** (−87,0% em relação aos 347 MB).

---

## Consequências

- **Positivas:** redução drástica de tamanho de imagem e consumo de RAM; cold start sub-segundo; menor superfície de ataque (`distroless` + `readOnlyRootFilesystem: true`); paridade total de contratos validada por `go test -v -race ./...` (incluindo paridade de labels contra `web/src/labels.ts`).
- **Trade-offs:** ambiente de desenvolvimento da API e ingestão passa a usar Docker-first com `golang:1.26-bookworm` (`docker-compose.dev.yml`) para manter zero dependência de toolchain no host; a imagem do pipeline continua baseada em Python exclusivamente por causa do `dbt-bigquery`.

---

## Referências
- `docs/specs/035-migracao-ingestao-go/spec.md`
- `docs/specs/036-migracao-api-go/spec.md`
