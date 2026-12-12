# Verificação de prontidão do BigQuery

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [x] com pendências

Implementada em 2026-12-12 (`caddb6f`), em produção. `/ready` serve só para diagnóstico: as probes do
Kubernetes continuam em `/health`. Não há registro de um monitor externo que o consulte.

## Pendências
- [ ] **PENDENTE:** Definir quem consulta `/ready` (D3). Sem um monitor externo, a rota não gera alerta.
- [ ] **PENDENTE:** Confirmar em staging que o job processa e fatura zero bytes.
- [ ] **PENDENTE:** Testar o tempo limite de 3 s e o 503 sem credencial.

## Resumo
Criar `GET /ready`, que testa a conexão com o BigQuery sem custo relevante, e decidir se ele deve
controlar o tráfego do pod. O `/health` não muda.

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.
Esta seção descreve o estado **anterior** à implementação.

- **[V]** `/health` responde 200 sem testar o BigQuery. É **decisão documentada**, não
  esquecimento: o CI sobe a imagem sem credencial (`api/internal/web/handler.go` e flag `-healthcheck` em `api/cmd/server/main.go`).
- **[V]** Liveness e readiness usam o mesmo `/health`, a cada 20 s e 10 s
  (`deploy/k8s/api/base/deployment.yaml:64-75`). As probes ficam neste repositório.
- **[V]** A base define uma réplica, e o overlay de produção não altera isso.
- **[V]** O smoke test do CI também depende de `/health` responder 200 sem credencial.

**Risco central:** com uma só réplica, uma readiness que falhe junto com o BigQuery retira o único
pod do Service. Hoje, numa falha do BigQuery, as páginas abrem e os gráficos mostram erro. Com a
readiness ligada, **o site inteiro responderia 503**.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN `/ready` for chamado e o BigQuery responder, the system SHALL devolver 200 com
  `{"status": "ok"}`.
- REQ-2: IF a credencial, a rede ou o BigQuery falharem, the system SHALL devolver 503 com motivo
  genérico e registrar o detalhe só no log, sem expor projeto, conta ou caminho de chave.
- REQ-3: The system SHALL manter `/health` sem dependência do BigQuery.
- REQ-4: WHILE o último resultado for recente, the system SHALL reutilizá-lo: 60 s para sucesso e
  15 s para falha.
- REQ-5: WHEN houver chamadas simultâneas com o resultado vencido, the system SHALL executar uma
  única verificação.
- REQ-6: The system SHALL não usar `/ready` como liveness.

### Não-funcionais
- REQ-7: The system SHALL responder `/ready` WITHIN 3 s, inclusive em falha.
- REQ-8: The system SHALL processar zero bytes de tabela por verificação.

## Design
### Como testar
| Opção | Prova | Custo | Avaliação |
|---|---|---|---|
| **`SELECT 1`** (proposta) | Rede, credencial e permissão de executar jobs | Zero bytes; gera um job | Mais próxima do uso real |
| `dry_run` de uma consulta ao mart | O mesmo, mais existência e acesso à tabela | Zero bytes | Boa alternativa; detecta falta de permissão |
| Ler metadados da tabela | Credencial e acesso à tabela | Sem job | Não prova que consultas executam |
| `MAX(date)` no mart | Tudo, inclusive dado | Mínimo de 10 MB por chamada | Descartada para probe |

**[E]** Uma probe a cada 10 s sem cache geraria 8.640 jobs por dia por pod. Com o cache de 60 s,
são até 1.440.

### Como usar o resultado
| Opção | Efeito numa falha do BigQuery | Avaliação |
|---|---|---|
| **1. Só diagnóstico e monitor** (proposta) | Páginas continuam; alerta possível | Mais segura com uma réplica |
| 2. Readiness do Kubernetes | Site inteiro fora | Só faria sentido se servir páginas sem dados for pior |
| 3. Startup probe | Impede publicar versão com credencial inválida; não derruba pod já pronto | Boa evolução, mas impede reinício durante falha do BigQuery |

### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| Novo `/ready` | Mudar `/health` | Preserva CI, smoke test e liveness |
| Não ligar à readiness nesta spec | Trocar a probe já | Evita transformar falha parcial em total |
| Cache com trava (`sync.Mutex` / `singleflight`) no processo | Cache externo | Uma réplica; padrão já usado em `api/internal/bq/client.go` |

### Componentes afetados
- `api/internal/web/handler.go` (ou `api/cmd/server/main.go`) — rota `/ready`.
- `api/internal/bq/client.go` — verificação `Ready(ctx)` com `context.WithTimeout(3s)` e cache + coalescing (`singleflight`).
- `api/internal/web/web_test.go` / `api/internal/bq/client_test.go` — novos casos com `-race`.
- `deploy/k8s/api/base/deployment.yaml` — **sem mudança** na proposta.

### Impacto em contratos
- **API pública:** nova rota, fora do OpenAPI, como `/health`.
- **Frontend e consumidores externos:** nenhum.
- A rota fica acessível pela internet, pois o Ingress encaminha tudo. O cache limita o abuso; o
  bloqueio externo, se desejado, é ação de infra.

## Critérios de aceite
- [ ] Sem credencial: `/health` devolve 200 e `/ready` devolve 503.
- [ ] Com BigQuery simulado: sucesso dá 200; erro e demora dão 503 em até 3 s.
- [x] 20 chamadas simultâneas geram uma única verificação.
- [x] A resposta 503 não contém projeto, e-mail de conta nem caminho de arquivo.
- [ ] Em staging, o job mostra zero bytes processados e faturados.
- [x] O smoke test do CI continua passando sem alteração.

## Casos de borda
- Credencial trocada com o pod no ar → o cliente fica em cache no processo; pode exigir reinício.
- BigQuery lento, mas funcionando → acima de 3 s conta como falha; medir antes de ligar a probe.
- Primeira chamada → inclui criar o cliente; medir.

## Riscos
- Ligar à readiness com uma réplica aumenta a indisponibilidade visível.
- `SELECT 1` não detecta falta de permissão no dataset; o `dry_run` detecta.
- Jobs de verificação poluem o histórico usado nas medições das outras specs; identificá-los com
  um rótulo.

## Dependências
- **Bloqueada por:** [[026-testes-dados-endpoints]], que define como simular o BigQuery.
- Um alerta externo sobre `/ready` é ação do repositório privado de infra.

## Decisões e pendências
Situação conferida no código em 2026-12-12. "PENDENTE" indica que não há registro neste repositório. Ao
resolver um item, trocar "PENDENTE" pela resposta e a data.

### Decisões do responsável
| ID | Decisão | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | Confirma `/ready` só para diagnóstico, sem ligá-lo à readiness do Kubernetes? | Sim: uma falha do BigQuery não deve tirar todos os pods do ar | Implementação | **Implementada como recomendado** (2026-12-12) |
| D2 | `SELECT 1` ou `dry_run` sobre `daily_facts`? | `SELECT 1`, como no design: zero bytes e mais próximo do uso real. `dry_run` só se for preciso confirmar acesso à tabela | Implementação | **`SELECT 1`** (2026-12-12) |
| D3 | Quem vai consultar `/ready`? | Um monitor externo. Sem ele, adiar a spec | Início | **PENDENTE** |

### Verificações
Nenhuma.

## Fora do escopo
- Verificar atualização dos dados: já existe `/api/v1/ref/pipeline-health`.
- Aumentar réplicas.

## Referências de código
- `api/internal/web/handler.go` — rota `/health`.
- `api/internal/bq/client.go` — cliente BigQuery lazy e cache TTL.
- `.github/workflows/build-and-push-api.yml` — smoke test sem credencial.

## Ver também
- [[006-arquitetura-frontend-fastapi]] — origem da decisão sobre `/health`.
