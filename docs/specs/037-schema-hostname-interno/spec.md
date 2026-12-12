# Hostname interno exposto no campo `$schema` da API

## Tipo
[ ] Nova feature  [ ] Melhoria  [x] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[x] draft  [ ] em implementação  [ ] implementado  [ ] arquivado  [x] com pendências

Registrada em 2026-12-12. Nada implementado.

## Pendências
- [ ] **PENDENTE:** decidir a opção (D1) e implementar a correção.
- [ ] **PENDENTE:** publicar em staging e produção e conferir na URL pública.

## Resumo
Parar de expor o hostname interno do Ingress nas respostas JSON públicas de `/api/v1/*`.

## Contexto
Encontrado em 2026-12-12, durante a revisão da documentação.

- As respostas que são objetos JSON, inclusive as de erro, trazem em produção um campo como:
  `"$schema":"https://weather-analytics-production.internal/schemas/DateMetaResponse.json"`.
- Respostas que são listas (ex.: `/api/v1/ref/mesorregioes`) não têm o campo. O `/openapi.json` não
  contém o hostname.
- O link não abre fora da rede interna. O schema é público em `/schemas/*.json`, na URL do site.

**Severidade: baixa.** Revela um nome interno, que já consta nos overlays deste repositório, e não dá
acesso a nada.

## Investigação
- `huma.DefaultConfig` (`api/cmd/server/main.go`) ativa, por meio de `CreateHooks`, o recurso que
  inclui o `$schema` e o cabeçalho `Link` nas respostas.
- A biblioteca (`huma/v2` v2.41.0, `transforms.go`, `getSchemaHost`) monta a URL com o
  `X-Forwarded-Host`, o `Forwarded` ou o `Host` da requisição, nessa ordem.
- O Ingress atende pelo host `weather-analytics-production.internal`
  (`deploy/k8s/api/overlays/production/ingress.yaml`), então é esse o nome que chega à API.
- O frontend não usa `$schema` (nenhuma ocorrência em `web/src/`).
- Teste em cópia descartável, com um host interno simulado: com `CreateHooks = nil`, o campo e o
  cabeçalho `Link` somem, e `/openapi.json`, `/docs` e `/schemas/*.json` continuam respondendo 200.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN um endpoint `/api/v1/*` responder, com sucesso ou erro, the system SHALL não incluir
  hostname interno no corpo nem nos cabeçalhos.
- REQ-2: The system SHALL manter os demais campos das respostas sem alteração.
- REQ-3: The system SHALL manter `/openapi.json` e `/docs` funcionando.

## Design
### Decisões de arquitetura
| Opção | Vantagens | Desvantagens |
|---|---|---|
| **A.** `humaCfg.CreateHooks = nil` (recomendada) | Uma linha; resolve em todos os ambientes; reduz o corpo das respostas | Remove o `$schema`, que também sai do OpenAPI |
| **B.** Informar o host público por configuração | Mantém o `$schema` com link válido | Exige variável por ambiente e código para sobrepor o host |
| **C.** Ajustar o proxy para repassar o host público | Não muda o código | Depende do repositório de infra e afeta o roteamento por host |

**Recomendação:** A. Ninguém usa o campo neste repositório, e ele não existia no contrato original da
API, anterior à [[036-migracao-api-go]].

### Componentes afetados
- `api/cmd/server/main.go` — configuração do Huma.
- `api/internal/handlers/handlers_test.go` — teste de regressão. O helper `setupTestAPI` deve usar a
  mesma configuração do servidor; convém extraí-la para uma função comum.

### Impacto em contratos
- **API:** sai o campo opcional `$schema` das respostas, dos schemas e o cabeçalho `Link`.
- **Frontend:** nenhum.
- **Consumidores externos:** nenhum conhecido (ver V1).

## Critérios de aceite
- [ ] Teste com um `Host` interno simulado confirma que o nome não aparece no corpo nem nos
  cabeçalhos, em respostas 200, 404 e 422.
- [ ] `/openapi.json` e `/docs` respondem 200.
- [ ] `go test -v -race ./...` passa em `api/`.
- [ ] Em produção, `curl -i https://weather.jeysel.dev/api/v1/ref/daily-meta` não mostra `.internal`.

## Casos de borda
- Requisição com `X-Forwarded-Host` forjado → o valor não aparece na resposta.
- Erros gerados pela própria biblioteca (ex.: validação de parâmetro) → também sem o campo.

## Decisões e pendências

| ID | Item | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | Qual opção adotar? | A | Implementação | **PENDENTE** |
| V1 | Algum consumidor externo usa o `$schema`? | Perguntar ao responsável | Opção A | **PENDENTE** |

## Fora do escopo
- Renomear os hosts internos ou mudar o Ingress.

## Referências de código
- `api/cmd/server/main.go` — `huma.DefaultConfig`.
- `deploy/k8s/api/overlays/*/ingress.yaml` — hosts internos.

## Ver também
- [[036-migracao-api-go]] — adoção do Huma v2.
