# Mart por mesorregião e dia

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [x] com pendências

Implementada em 2026-12-12: mart em `caddb6f`, API em `a7ea052`, ambos em produção. Os três endpoints
leem o novo mart. Os bytes antes e depois, a comparação da spec 026 e o teste dbt das contagens não
têm registro neste repositório.

## Pendências
- [ ] **PENDENTE:** Medir os bytes processados e faturados, antes e depois (V1), e decidir se o mart se justifica sem economia (D2).
- [ ] **PENDENTE:** Criar o teste dbt que confere as contagens com `daily_facts`.
- [ ] **PENDENTE:** Comparar as respostas de antes e depois (depende da comparação da [[026-testes-dados-endpoints]]).

## Resumo
Criar um mart com uma linha por mesorregião e dia para os gráficos de tendência e anomalia da
página Temperatura.

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.
Esta seção descreve o estado **anterior** à implementação.

- **[V]** `/temperatura/tendencia-mesorregiao` e `/temperatura/anomalia` agrupam
  `mart_climate__daily_facts` por `date` e `mesoregion` a cada chamada
  (`api/internal/handlers/temperatura.go`).
- **[V]** `/precipitacao/heatmap-mesorregiao` usa o mesmo grão
  (`api/internal/handlers/precipitacao.go`).
- **[V]** São 8 macrorregiões. O nome da coluna, `mesoregion`, é histórico.
- **[E]** O mart teria 8 linhas por dia, contra 295 hoje. Desde 2021 seriam cerca de 17 mil linhas.

**Ganho esperado [E]:** menos linhas processadas e SQL mais simples. **Pode não haver economia
financeira:** as consultas já filtram por `date`, leem poucos MB e caem no mínimo cobrado de 10 MB
por tabela. A VERIFICAR com medição antes de implementar.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN o dbt executar, the system SHALL materializar `mart_climate__mesoregion_daily`
  com uma linha por `date` e `mesoregion`.
- REQ-2: The system SHALL guardar, por linha, as médias de `temp_avg_c`, `temp_anomaly_c` e
  `precipitation_mm` sem arredondamento, e a quantidade de valores não nulos de cada métrica.
- REQ-3: WHEN `/temperatura/tendencia-mesorregiao` ou `/temperatura/anomalia` forem chamados, the
  system SHALL ler do novo mart e devolver a mesma resposta de hoje.
- REQ-4: The system SHALL manter o arredondamento na API: 1 casa na tendência, 2 na anomalia.
- REQ-5: IF o histórico de `daily_facts` for corrigido, inclusive a macrorregião de um município,
  the system SHALL refletir a correção na execução seguinte do dbt.
- REQ-6: IF houver mais de uma linha por data e mesorregião, the system SHALL falhar no teste dbt.

### Não-funcionais
- REQ-7: The system SHALL não aumentar os bytes faturados das duas consultas.

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| `table`, reconstruída de `daily_facts` | Incremental | Tabela pequena; capta correções antigas e não guarda histórico próprio |
| Médias sem arredondar, mais contagens | Só o valor exibido | Permite reagregar por período sem fazer média de médias |
| Sem partição; cluster por `date` é opcional | Partição mensal | **[E]** cerca de 1 MB no total |
| Data-âncora continua vindo de `daily_facts` | Âncora do novo mart | Mantém o cache e a regra atuais |

Por ser `table` derivada de `daily_facts`, pode ser recriada sem perda. O aviso contra
`--full-refresh` continua valendo para `daily_facts`: ao selecionar modelos, **não** incluir os
ancestrais com essa opção.

### Componentes afetados
- `dbt/models/marts/mart_climate__mesoregion_daily.sql` — novo.
- `dbt/models/marts/schema/mart_climate.yml` — descrição e testes.
- `api/internal/handlers/temperatura.go` — duas consultas.
- `docs/steering/weather-analytics.md` — linhagem.

### Impacto em contratos
- **API e tipos em `web/src/pages/temperatura.ts`:** nenhum.
- **Consumidores externos:** nenhum conhecido.

### Ordem de publicação
Publicar o pipeline, executar a carga, conferir a tabela e só então publicar a API.

## Critérios de aceite
- [ ] Comparação da spec 026 sem diferenças para 7, 30 e 90 dias, com e sem mesorregião.
- [x] Teste dbt de unicidade em `date` + `mesoregion`.
- [ ] Teste dbt confere, por data, a soma das contagens com o número de linhas de `daily_facts`
  com valor não nulo.
- [ ] Bytes processados e faturados registrados, antes e depois.
- [ ] Se não houver redução de bytes faturados nem ganho de tempo, a decisão de manter ou
  arquivar é registrada.

## Casos de borda
- `mesoregion` nula → preservar a linha, porque a API atual não a exclui.
- Dia com municípios faltando → média dos presentes, como hoje; a contagem mostra a falta.
- Todos os valores nulos → média nula, não zero.

## Riscos
- Diferença na última casa decimal por soma de `FLOAT64` em ordem diferente.
- API publicada antes do mart responde com erro.

## Dependências
- **Bloqueada por:** [[026-testes-dados-endpoints]].
- Independente de [[027-revisao-clustering]]. Se a tabela base for trocada, executar depois.

## Decisões e pendências
Situação conferida no código em 2026-12-12. "PENDENTE" indica que não há registro neste repositório. Ao
resolver um item, trocar "PENDENTE" pela resposta e a data.

### Decisões do responsável
| ID | Decisão | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | Incluir `/precipitacao/heatmap-mesorregiao` agora? | Sim: o mart já terá a métrica | Implementação | **Implementada como recomendado** (2026-12-12) |
| D2 | Se não houver economia medida, o ganho de organização basta? | Não: sem economia, arquivar com os números | Implementação | **PENDENTE** |

### Verificações
| ID | A VERIFICAR | Como resolver | Bloqueia | Situação |
|---|---|---|---|---|
| V1 | Qual a redução real em bytes faturados, dado o mínimo de 10 MB por tabela? | Medir antes de implementar, com cache desligado e limite de bytes | D2 | **PENDENTE** |

## Fora do escopo
- `/relatorio-macrorregiao`, que também conta municípios e alertas.
- Renomear `mesoregion`.

## Referências de código
- `api/internal/handlers/temperatura.go` — consultas atuais.
- `deploy/reconcile_mesoregion.sql` — correção de macrorregião no histórico.

## Ver também
- [[007-pagina-temperatura]] — regras dos dois gráficos.
- [[008-pagina-precipitacao]] — heatmap de mesmo grão.
