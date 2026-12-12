# Revisão do clustering dos marts climáticos

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[x] draft  [ ] em implementação  [ ] implementado  [ ] arquivado  [x] com pendências

Rascunho de 2026-12-12 (stack Go 1.26), aguardando revisão humana. Nada implementado.

## Pendências
- [ ] **PENDENTE:** Medir as consultas por município e escolher entre as opções A, B e C. Bloqueada pela comparação da [[026-testes-dados-endpoints]].
- [ ] **PENDENTE:** Responder D1, D2, V1, V2 e V3 (ver a seção "Decisões e pendências").

## Resumo
Decidir, com medição, como alinhar o clustering por `location_id` às consultas que filtram por
`city_name`: mudar as consultas (A), mudar as tabelas (B) ou não mudar nada (C).

> ## AVISO: não usar `--full-refresh`
> **Nunca** executar `dbt run --full-refresh` em `mart_climate__daily_facts`. Uma reconstrução
> completa já destruiu o histórico em produção, recuperado por time travel
> (`dbt/models/marts/mart_climate__daily_facts.sql:20-27`). O mesmo vale para
> `mart_climate__hourly_facts`, cuja origem expira em ~450 dias.
> Qualquer mudança de partição ou cluster é feita por **cópia da tabela e troca**.

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.

- **[V]** `daily_facts`: partição mensal, cluster `location_id, year_month`.
- **[V]** `hourly_facts`: partição diária, cluster `location_id, mesoregion`.
- **[V]** `alerts`: partição mensal, cluster `severity, alert_type, mesoregion`.
- **[V]** As consultas por município filtram `city_name` em `cidades`, `comparativo`, `horario`,
  `relatorio_horario`, `relatorio_cidade` e `relatorio_mensal`, e em `relatorio_chuva_acumulada`
  quando há cidade. Nenhuma filtra `location_id`.
- **[V]** No seed há 295 municípios, 295 nomes distintos e 295 `location_id`. A conversão de nome
  para identificador é um para um.

**O ganho pode ser nulo [E].** O clustering só reduz leitura quando há vários blocos a descartar.
Uma partição mensal de `daily_facts` tem cerca de 295 × 30 = 8.850 linhas, e uma diária de
`hourly_facts` tem 295 × 24 = 7.080. São partições de poucos MB. Além disso, o BigQuery cobra no
mínimo 10 MB por tabela consultada, então reduzir abaixo disso não muda a conta. A VERIFICAR.

**[V] Achado relacionado, já corrigido:** `api/internal/handlers/relatorio_mensal.go` filtrava só por
`year_month`. Desde a [[033-filtro-particao-relatorio-mensal]] (`caddb6f`), filtra também por `date`,
a coluna de partição. A medição desta spec deve usar a consulta atual.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN a avaliação começar, the system SHALL registrar bytes processados e faturados das
  consultas por município, com parâmetros fixos.
- REQ-2: The system SHALL comparar as opções A, B e C pelos mesmos parâmetros e registrar a
  decisão nesta spec.
- REQ-3: WHEN uma opção for implementada, the system SHALL devolver respostas iguais às
  anteriores, segundo a comparação da spec 026.
- REQ-4: movido para a [[033-filtro-particao-relatorio-mensal]].
- REQ-5: IF a opção B for escolhida, the system SHALL seguir o procedimento de cópia e troca
  abaixo, com conferência antes da troca e caminho de volta.

### Não-funcionais
- REQ-6: The system SHALL só adotar A ou B se os **bytes faturados** caírem ao menos 30% em alguma
  consulta real da aplicação. Caso contrário, vale a opção C.

## Design
### Decisões de arquitetura
| Opção | Vantagens | Desvantagens |
|---|---|---|
| **A.** Consultas filtram `location_id` | Não toca em tabelas; reversível por deploy | Exige converter nome em identificador na API |
| **B.** Cluster passa a começar por `city_name` | Consultas não mudam | Cópia e troca em tabelas com histórico; altera o dbt |
| **C.** Manter como está | Sem risco | Cluster e consultas seguem desalinhados |

**Recomendação do rascunho:** medir, com a spec 033 já aplicada, e só então escolher entre A e C. B tem o
maior risco e atende às mesmas consultas que A.

**Se for A:** estender o cache de municípios de `api/internal/handlers/ref.go` (`Service`) para guardar `city_name` e `location_id`.
A API continua recebendo e devolvendo o nome. A lista de `/horario/cidades` vem da própria tabela
horária e precisa do mesmo tratamento.

**Se for B, procedimento obrigatório:**
1. Pausar a carga diária.
2. Registrar contagem de linhas, datas mínima e máxima e somas de controle por mês.
3. Criar uma tabela nova com o histórico completo, a partição e o cluster desejados.
4. Conferir a nova tabela contra os números do passo 2. Se algo divergir, parar.
5. Renomear a atual para backup e a nova para o nome definitivo.
6. Publicar a configuração dbt correspondente **antes** da próxima carga.
7. Executar a carga incremental, sem `--full-refresh`, e conferir de novo.
8. Manter o backup por ao menos 30 dias.

Volta: renomear o backup para o nome original e reverter a configuração do dbt.

A VERIFICAR: como `dbt-bigquery 1.9.1` reage, numa execução incremental comum, quando a
configuração de partição ou cluster difere da tabela existente. Testar em dataset descartável.

### Componentes afetados
- A: `api/internal/handlers/ref.go` e os handlers por município em `api/internal/handlers/`.
- B: modelos e descrições em `dbt/models/marts/` e as tabelas no BigQuery.

### Impacto em contratos
- **API, frontend e consumidores externos:** nenhuma mudança de formato ou parâmetro.

## Critérios de aceite
- [ ] Tabela de medição preenchida: consulta, parâmetros, bytes processados e faturados, em cada
  opção, com cache de resultados desligado.
- [ ] Decisão registrada com base no REQ-6.
- [ ] Comparação da spec 026 sem diferenças nos endpoints alterados.
- [ ] Se B: contagens, datas e somas iguais antes e depois, e backup existente.

## Casos de borda
- Município novo no seed, ainda sem dados → resposta vazia, como hoje.

## Riscos
- Opção B mal executada pode perder histórico.
- `dry_run` em tabela clusterizada informa um limite superior; usar os bytes da execução real.
- Medir tem custo; limitar com `MaxBytesBilled`.

## Dependências
- **Bloqueada por:** [[026-testes-dados-endpoints]], na parte que falta (comparação contra o
  BigQuery). A [[033-filtro-particao-relatorio-mensal]] já foi implementada.
- Coordenar com [[030-avaliacao-particao-mensal-hourly]]: se ambas mudarem `hourly_facts`, fazer
  uma única cópia e troca.

## Decisões e pendências
Nada abaixo foi decidido. A recomendação é do rascunho. Ao resolver um item, trocar "PENDENTE" pela
resposta e a data.

### Decisões do responsável
| ID | Decisão | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | O corte de 30% nos bytes faturados é adequado? | Sim: abaixo disso o ganho não paga o risco | Escolha entre A, B e C | **PENDENTE** |
| D2 | Corrigir a documentação sobre a retenção da origem diária (ver V3)? | Sim, após V3, junto com a primeira mudança no modelo | Não bloqueia | **PENDENTE** |

### Verificações
| ID | A VERIFICAR | Como resolver | Bloqueia | Situação |
|---|---|---|---|---|
| V1 | Quantos bytes as consultas por município processam e faturam hoje? | Medição do REQ-1, depois da [[033-filtro-particao-relatorio-mensal]] | D1 | **PENDENTE** |
| V2 | Como o `dbt-bigquery 1.9.1` reage quando partição ou cluster diferem da tabela existente? | Execução incremental em dataset descartável | Opção B | **PENDENTE** |
| V3 | A origem diária guarda só uma janela recente ou não expira? O comentário em `mart_climate__daily_facts.sql:20-27` diz a primeira coisa; `ingest/internal/ingest/bigquery.go` e o steering, a segunda | Conferir a expiração e a data mínima de `open_meteo_daily`. Até lá, tratar o histórico como irrecuperável | D2 | **PENDENTE** |

## Fora do escopo
- Mudar a granularidade da partição de `hourly_facts` (spec 030).
- Mudar a chave pública de município na API.

## Referências de código
- `dbt/models/marts/mart_climate__daily_facts.sql:1-27` — configuração e aviso.
- `dbt/models/marts/mart_climate__hourly_facts.sql:1-18` — configuração.
- `dbt/seeds/locations.csv` — correspondência de nomes.

## Ver também
- [[014-camada-referencia]] — lista de municípios em cache.
