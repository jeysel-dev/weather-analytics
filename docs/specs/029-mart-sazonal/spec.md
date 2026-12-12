# Mart sazonal

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [x] com pendências

Implementada em 2026-12-12: mart em `caddb6f`, API em `a7ea052`, ambos em produção. O período continua
limitado por `dim_datas`, até a decisão da [[034-avaliacao-periodo-sazonal]]. Os bytes antes e depois e
a comparação da spec 026 não têm registro neste repositório.

## Pendências
- [ ] **PENDENTE:** Medir os bytes processados e faturados, antes e depois.
- [ ] **PENDENTE:** Conferir e registrar a primeira data do mart (`first_date`).
- [ ] **PENDENTE:** Levantar quantas aberturas da home não usam o cache do BigQuery (V1).
- [ ] **PENDENTE:** Comparar as respostas de antes e depois (depende da comparação da [[026-testes-dados-endpoints]]).

## Resumo
Calcular o resumo por estação do ano uma vez por carga, para `/temperatura/sazonal` deixar de
varrer a tabela diária inteira a cada chamada.

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.
Esta seção descreve o estado **anterior** à implementação.

- **[V]** A consulta junta `daily_facts` com `dim_datas` e não tem filtro de data
  (`api/internal/handlers/temperatura.go`). É a única dos gráficos de temperatura sem janela.
- **[V]** É chamada ao abrir a home (`web/src/pages/home.ts:45`).
- **[E]** Com ~640 mil linhas desde 2021 e seis colunas lidas, são cerca de 30 a 55 MB por execução
  não atendida pelo cache de resultados do BigQuery.
- **[V]** O resultado tem no máximo 4 linhas.

**[V] Achado: a consulta ignora dados anteriores a 2024.** `dim_datas` começa em 2024-01-01
(`dbt/models/marts/dim_datas.sql:17`) e a junção é `INNER JOIN`. A
[[002-daylight-hours-threshold]] registra dados de 2021 a 2025 no mart diário. As médias exibidas,
portanto, não usam 2021 a 2023, e nada na tela informa isso. O assunto é avaliado na
[[034-avaliacao-periodo-sazonal]].

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN o dbt executar, the system SHALL materializar `mart_climate__seasonal` com uma
  linha por estação.
- REQ-2: The system SHALL calcular as cinco médias atuais (máxima, média, mínima, amplitude e
  chuva diária) com o mesmo arredondamento.
- REQ-3: WHEN `/temperatura/sazonal` for chamado, the system SHALL ler só o novo mart e devolver
  Verão, Outono, Inverno e Primavera, nessa ordem, no formato atual.
- REQ-4: The system SHALL guardar no mart a primeira e a última data e a quantidade de dias usados.
- REQ-5: The system SHALL preservar o período atual, limitado por `dim_datas`, até que a
  [[034-avaliacao-periodo-sazonal]] seja decidida.
- REQ-6: IF o mart tiver estação repetida, desconhecida ou nula, the system SHALL falhar no teste
  dbt.

### Não-funcionais
- REQ-7: The system SHALL faturar no máximo o mínimo cobrado pelo BigQuery em cada chamada.

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| `table` de até 4 linhas | Incremental | Resultado mínimo, recalculado inteiro a cada carga |
| Calcular a partir de `daily_facts` | Reaproveitar o mart da spec 028 | Evita dependência e média de médias |
| Primeiro manter os números; depois discutir o período | Corrigir tudo junto | Separa desempenho de mudança visível de resultado |

A varredura completa passa a ocorrer uma vez por dia, na carga. A economia depende do número de
aberturas da home que não usam o cache. A VERIFICAR no histórico de jobs.

### Componentes afetados
- `dbt/models/marts/mart_climate__seasonal.sql` — novo.
- `dbt/models/marts/schema/mart_climate.yml` — descrição e testes.
- `api/internal/handlers/temperatura.go` — consulta.
- `docs/steering/weather-analytics.md` — linhagem.

### Impacto em contratos
- **API e `web/src/pages/home.ts`:** nenhuma mudança. Período e quantidade ficam só no mart.
- **Consumidores externos:** nenhum conhecido.

### Ordem de publicação
Pipeline e carga primeiro; API depois.

## Critérios de aceite
- [ ] Comparação da spec 026 sem diferenças para `/temperatura/sazonal`, com os mesmos dados.
- [x] Testes dbt: estação única, não nula e entre os quatro valores aceitos.
- [x] A nova consulta da API não referencia `daily_facts` nem `dim_datas`.
- [ ] Bytes processados e faturados registrados antes e depois.
- [ ] Primeira data do mart conferida e registrada nesta spec.

## Casos de borda
- Estação sem dados → linha ausente, como hoje.
- Tabela vazia → `{"rows": []}`.
- Estação atual incompleta → entra na média, como hoje.

## Riscos
- Estender o período mudaria os números da home. Por isso exige decisão própria.
- API publicada antes do mart responde com erro.

## Dependências
- **Bloqueada por:** [[026-testes-dados-endpoints]].
- Independente de [[028-mart-mesorregiao-dia]].
- Relacionada: [[034-avaliacao-periodo-sazonal]]. Não bloqueia; se o período mudar, o mart é
  recalculado.

## Decisões e pendências
Situação conferida no código em 2026-12-12. "PENDENTE" indica que não há registro neste repositório. Ao
resolver um item, trocar "PENDENTE" pela resposta e a data.

### Decisões do responsável
| ID | Decisão | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | Calcular só o período atual, limitado por `dim_datas`? | Sim: manter os números nesta spec. O período e sua exibição na home são decididos na [[034-avaliacao-periodo-sazonal]] | REQ-5 | **Implementada como recomendado** (2026-12-12) |

### Verificações
| ID | A VERIFICAR | Como resolver | Bloqueia | Situação |
|---|---|---|---|---|
| V1 | Quantas aberturas da home não são atendidas pelo cache do BigQuery? | Histórico de jobs, com autorização | Avaliar se vale fazer | **PENDENTE** |

## Fora do escopo
- Sazonalidade por município, macrorregião ou ano.
- Alterar `dim_datas`.

## Referências de código
- `api/internal/handlers/temperatura.go` — consulta atual.
- `dbt/models/marts/dim_datas.sql` — período e definição das estações.

## Ver também
- [[007-pagina-temperatura]] — router onde o endpoint está.
