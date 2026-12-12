# Filtro de partição no relatório mensal

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [x] com pendências

Implementada em 2026-12-12 (`caddb6f`), em produção. Os bytes antes e depois e a comparação da spec 026
não têm registro neste repositório.

## Pendências
- [ ] **PENDENTE:** Medir os bytes processados e faturados, antes e depois, com o cache desligado (V1).
- [ ] **PENDENTE:** Comparar as respostas de antes e depois (depende da comparação da [[026-testes-dados-endpoints]]).

## Resumo
Fazer `/relatorio-mensal/dados` filtrar também pela coluna de partição, para ler só os meses
pedidos.

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.
Esta seção descreve o estado **anterior** à implementação.

- **[V]** `mart_climate__daily_facts` é particionada por mês na coluna `date`.
- **[V]** `api/internal/handlers/relatorio_mensal.go` filtra por `city_name` e `year_month`. Esta
  é uma coluna de texto e não participa da partição.
- **[V]** O mesmo filtro vale para as três consultas do endpoint: meses, subtotais e total.
- **[E]** Sem filtro em `date`, o BigQuery tende a ler todas as partições três vezes, qualquer que
  seja o período. `year_month` é a segunda coluna do cluster, o que pode reduzir um pouco a
  leitura.
- **[E]** O ganho em custo pode ser limitado pelo mínimo de 10 MB cobrado por tabela consultada.

Este item era o REQ-4 da [[027-revisao-clustering]]. Virou spec própria porque não depende da
escolha do clustering.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN `/relatorio-mensal/dados` for consultado, the system SHALL filtrar `date` do
  primeiro dia do mês inicial ao último dia do mês final.
- REQ-2: The system SHALL devolver os mesmos valores, formato e ordem de hoje.
- REQ-3: IF `inicio` ou `fim` tiver mês inexistente, como `2025-13`, the system SHALL responder 422.

### Não-funcionais
- REQ-4: WHEN o intervalo for de um mês, the system SHALL processar menos bytes do que hoje.

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| Converter os meses em `civil.Date` em Go e enviar como parâmetros `DATE` | Converter `year_month` no SQL | Uma expressão sobre a coluna não permite descartar partições |
| Intervalo `date >= início` e `date < primeiro dia do mês seguinte ao final` | Calcular o último dia | Evita erro com meses de 28 a 31 dias |
| Manter o filtro de `year_month` | Remover | Redundante, mas preserva o resultado e aproveita o cluster |

**Mês inválido:** **[V]** a validação atual (`^\d{4}-\d{2}$`) aceita `2025-13` e a consulta volta
vazia. Com a conversão em data, isso viraria erro 500 sem o REQ-3.

### Componentes afetados
- `api/internal/handlers/relatorio_mensal.go` — filtro e validação.
- `api/internal/handlers/handlers_test.go` — casos de mês (`2025-13`, `2025-00`, virada de ano, bissexto).

### Impacto em contratos
- **API:** mês inexistente passa de 200 vazio para 422. O restante não muda.
- **Frontend e consumidores externos:** nenhum impacto esperado.

## Critérios de aceite
- [ ] Comparação da spec 026 sem diferenças para um mês, um ano e a virada de ano.
- [x] As três consultas recebem os limites de `date` como parâmetros.
- [x] `2025-13` e `2025-00` devolvem 422.
- [ ] Bytes processados e faturados registrados aqui, antes e depois, com cache desligado.

## Casos de borda
- Mês inicial igual ao final → mês completo, incluindo o último dia.
- Mês final em dezembro → limite em 1º de janeiro do ano seguinte.
- Fevereiro de ano bissexto → inclui o dia 29.
- Ano `0000` ou `9999-12` → 422, pois a data não pode ser representada.

## Riscos
- Erro no limite superior cortaria o último dia do mês. Os testes de borda cobrem isso.

## Dependências
- **Bloqueada por:** [[026-testes-dados-endpoints]].
- **Bloqueia:** [[027-revisao-clustering]], que mede as consultas já corrigidas.
- Relacionada: [[031-relatorio-cidade-grouping-sets]]. Se a mesma técnica vier para o relatório
  mensal, fazer depois desta.

## Decisões e pendências
Situação conferida no código em 2026-12-12. "PENDENTE" indica que não há registro neste repositório. Ao
resolver um item, trocar "PENDENTE" pela resposta e a data.

### Decisões do responsável
| ID | Decisão | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | Entregar esta correção antes da avaliação de clustering? | Sim: é pequena e reversível | Ordem do trabalho | **Implementada como recomendado** (2026-12-12) |
| D2 | Mês inexistente passa a responder 422? | Sim | REQ-3 | **Implementada como recomendado** (2026-12-12) |

### Verificações
| ID | A VERIFICAR | Como resolver | Bloqueia | Situação |
|---|---|---|---|---|
| V1 | Quantos bytes o endpoint processa e fatura hoje, e depois? | Execução com cache desligado e `MaxBytesBilled` | Aceite | **PENDENTE** |

## Fora do escopo
- Mudar cluster ou partição.
- Unir as três consultas em uma.

## Referências de código
- `api/internal/handlers/relatorio_mensal.go` — validação e consultas.
- `dbt/models/marts/mart_climate__daily_facts.sql:16,51` — cluster e `year_month`.

## Ver também
- [[027-revisao-clustering]] — origem do achado.
