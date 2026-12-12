# Relatório por cidade em uma consulta, com GROUPING SETS

## Tipo
[ ] Nova feature  [ ] Melhoria  [ ] Bug fix  [x] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [x] com pendências

Implementada em 2026-12-12 (`caddb6f`), em produção. Os bytes faturados, o tempo mediano e a comparação
da spec 026 não têm registro neste repositório.

## Pendências
- [ ] **PENDENTE:** Medir os bytes faturados e o tempo mediano, antes e depois, sem cache (V1).
- [ ] **PENDENTE:** Decidir se a técnica vai para `relatorio_mensal.go` (D1), depois dessa medição.
- [ ] **PENDENTE:** Comparar as respostas de antes e depois (depende da comparação da [[026-testes-dados-endpoints]]).

## Resumo
Trocar as três consultas de `/api/v1/relatorio-cidade/dados` por uma, que devolve dias, subtotais e
total geral, sem mudar a resposta.

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.
Esta seção descreve o estado **anterior** à implementação.

- **[V]** O endpoint executa três consultas em sequência, com os mesmos filtros e a mesma tabela:
  linhas diárias, subtotal por cidade e total geral (`api/internal/handlers/relatorio_cidade.go`).
- **[V]** O total é calculado no SQL de propósito, para não fazer média de médias.
- **[E]** Cada consulta paga ao menos o mínimo de 10 MB; as três somam 30 MB. Uma só tende a
  faturar 10 MB e a eliminar duas idas ao BigQuery. A VERIFICAR.

**[V] Diferença que a unificação precisa respeitar:** as linhas diárias saem **sem
arredondamento**; subtotais e total saem com 1 casa. Aplicar `ROUND` em tudo mudaria a resposta.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN o relatório for pedido, the system SHALL fazer uma única consulta a `daily_facts`,
  além da validação de municípios em cache.
- REQ-2: The system SHALL obter os níveis cidade + dia, cidade e total geral com `GROUPING SETS`.
- REQ-3: The system SHALL identificar o nível de cada linha com `GROUPING()`, e não por valor nulo.
- REQ-4: The system SHALL devolver `dias`, `subtotais` e `total_geral` com os mesmos valores,
  ordem, arredondamento e tipos de hoje.
- REQ-5: IF não houver dados no período, the system SHALL devolver listas vazias e `total_geral`
  nulo.
- REQ-6: IF `cidades`, `inicio` ou `fim` forem inválidos, the system SHALL responder 404 ou 422
  como hoje.

### Não-funcionais
- REQ-7: The system SHALL reduzir os bytes faturados por requisição e não aumentar o tempo mediano.

## Design
Esboço, a validar:

```sql
SELECT
  GROUPING(city_name) AS g_cidade,
  GROUPING(date)      AS g_dia,
  city_name,
  date,
  -- linhas diárias, sem arredondamento
  MAX(temp_max_c)         AS dia_temp_max,
  MIN(temp_min_c)         AS dia_temp_min,
  SUM(precipitation_mm)   AS dia_precip,
  MAX(wind_speed_max_kmh) AS dia_vento,
  -- subtotais e total: as mesmas expressões de _AGG
  ...
FROM daily_facts
WHERE city_name IN (...) AND date BETWEEN @inicio AND @fim
GROUP BY GROUPING SETS ((city_name, date), (city_name), ())
ORDER BY g_cidade, city_name, g_dia, date
```

### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| `GROUPING SETS` com três níveis | `ROLLUP(city_name, date)` | Equivalentes aqui; a lista explícita é mais clara |
| Colunas separadas para dia e agregado | Um `ROUND` condicional | Evita arredondar o dia por engano |
| Uma consulta | Calcular subtotais em Go | Mantém a regra de não fazer média de médias |

**Premissa:** existe uma linha por município e dia. **[V]** `test_unique_daily_facts_pk.sql` testa
`location_id` + `date`, e o seed tem um nome por `location_id`. Se houvesse duplicata, a consulta
atual mostraria duas linhas e a nova mostraria uma.

### Componentes afetados
- `api/internal/handlers/relatorio_cidade.go` — consulta e separação dos níveis.
- `api/internal/handlers/handlers_test.go` — casos da spec 026 para este endpoint.

### Impacto em contratos
- **API e `web/src/pages/relatorio-cidade.ts`:** nenhum.
- **Consumidores externos:** links compartilhados continuam válidos.

## Critérios de aceite
- [ ] Comparação da spec 026 sem diferenças em: uma cidade e um dia; uma cidade e um ano; várias
  cidades; período sem dados; período com valores nulos.
- [x] Teste confirma exatamente uma chamada de consulta ao mart por requisição.
- [x] Teste confirma que as linhas diárias não são arredondadas.
- [ ] Bytes faturados e tempo mediano registrados antes e depois, sem cache.

## Casos de borda
- Sem linhas no filtro → o nível `()` ainda devolve uma linha com nulos. Não pode virar total.
- Todas as temperaturas nulas → `total_geral` nulo, como hoje.
- Cidade repetida no parâmetro → não duplica linhas.
- Uma só cidade → subtotal e total iguais, ambos presentes.

## Riscos
- Trocar níveis ao separar as linhas geraria totais errados com aparência correta. A comparação
  da spec 026 é obrigatória.
- A VERIFICAR: a mistura de `GROUPING()`, apelidos e ordenação proposta no BigQuery.

## Dependências
- **Bloqueada por:** [[026-testes-dados-endpoints]].
- Coordenar com [[027-revisao-clustering]]: a opção A altera o filtro da mesma consulta. Fazer uma
  depois da outra, não em paralelo.
- Relacionada: [[033-filtro-particao-relatorio-mensal]], no relatório mensal.

## Decisões e pendências
Situação conferida no código em 2026-12-12. "PENDENTE" indica que não há registro neste repositório. Ao
resolver um item, trocar "PENDENTE" pela resposta e a data.

### Decisões do responsável
| ID | Decisão | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | Aplicar o mesmo em `relatorio_mensal.go`, que também faz três consultas? | Só depois de medir esta, em spec seguinte | Não bloqueia | **PENDENTE** |

### Verificações
| ID | A VERIFICAR | Como resolver | Bloqueia | Situação |
|---|---|---|---|---|
| V1 | Quanto a consulta única fatura, comparada às três atuais? | Medição com cache desligado | Deploy | **PENDENTE** |
| V2 | O BigQuery aceita a mistura proposta de `GROUPING()`, apelidos e ordenação? | `dry_run`, que valida a sintaxe sem custo | Implementação | **Sim** (2026-12-12): a consulta responde em produção |

## Fora do escopo
- `/relatorio-mensal` e `/relatorio-macrorregiao`.
- Novas colunas ou limite de período.

## Referências de código
- `api/internal/handlers/relatorio_cidade.go` — consultas atuais e contratos JSON.

## Ver também
- [[013-pagina-relatorio-cidade]] — regras do relatório.
