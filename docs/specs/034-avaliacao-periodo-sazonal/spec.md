# Avaliação do período usado no resumo sazonal

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[x] draft  [ ] em implementação  [ ] implementado  [ ] arquivado  [x] com pendências

Rascunho de 2026-12-12 (stack Go 1.26), aguardando revisão humana. Nada implementado.

## Pendências
- [ ] **PENDENTE:** Executar a avaliação e escolher entre as opções A, B e C.
- [ ] **PENDENTE:** Responder D1, D2, D3, V2 e V3 e concluir V1 (dias por ano) (ver a seção "Decisões e pendências").

## Resumo
Decidir se as médias por estação da home devem incluir os dados de 2021 a 2023, hoje ignorados, e
se a tela deve informar o período. Esta spec é uma avaliação e termina numa decisão registrada.

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.

- **[V]** `dim_datas` cobre de 2024-01-01 a 2030-12-31 (`dbt/models/marts/dim_datas.sql:17`).
- **[V]** `mart_climate__seasonal` usa `INNER JOIN` com ela, o que descarta datas anteriores
  (`dbt/models/marts/mart_climate__seasonal.sql`). `/temperatura/sazonal` só lê esse mart.
- **[V]** A [[002-daylight-hours-threshold]] registra dados de 2021 a 2025 no mart diário.
- **[V]** A home diz "Médias históricas por estação", sem o período
  (`api/internal/web/templates/home.html:41`).
- **[V]** Nenhum endpoint da API consulta `dim_datas` diretamente. O mart guarda `first_date`,
  `last_date` e `days_count`, que podem informar o período na home.
- **[V]** O período 2024–2030 está documentado no README, no steering e no `dim_datas.yml`. Não
  foi encontrado motivo registrado para excluir os anos anteriores.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN a avaliação começar, the system SHALL registrar a primeira data e os dias
  disponíveis por ano em `mart_climate__daily_facts`.
- REQ-2: The system SHALL comparar as cinco médias de cada estação com e sem 2021 a 2023.
- REQ-3: WHEN a comparação terminar, the system SHALL registrar nesta spec a opção escolhida.
- REQ-4: IF o período mudar, the system SHALL atualizar a documentação e informar o período na
  home na mesma entrega.

### Não-funcionais
- REQ-5: The system SHALL não alterar tabelas de produção durante a avaliação.

## Design
### Decisões de arquitetura
| Opção | Vantagens | Desvantagens |
|---|---|---|
| A. Manter 2024 em diante e mostrar o período | Números não mudam; a tela fica clara | Usa menos histórico |
| B. `dim_datas` começar em 2021 e mostrar o período | Média com mais anos | Muda os números da home |
| C. Não mudar nada | Sem trabalho | "Históricas" continua sem dizer de quando |

**Recomendação do rascunho:** B, se V1 confirmar anos completos desde 2021; caso contrário, A. Mostrar
o período nos dois casos.

### Componentes afetados
- A e B: `api/internal/web/templates/home.html` e a forma de obter o período (API ou texto).
- B: `dbt/models/marts/dim_datas.sql`, `schema/dim_datas.yml`, `README.md` e
  `docs/steering/weather-analytics.md`.

### Impacto em contratos
- **API:** nenhum em C. Em A e B, campos opcionais de período, se vierem pela API.
- **Dados:** em B, os valores de `/temperatura/sazonal` mudam.
- **Consumidores externos:** ferramentas de BI que leiam `dim_datas` veriam mais linhas em B
  (ver V3).

## Critérios de aceite
- [ ] Cobertura por ano registrada nesta spec.
- [ ] Tabela das cinco médias por estação, com e sem 2021 a 2023.
- [ ] Opção escolhida, com motivo e data.
- [ ] Se A ou B: o período exibido confere com as datas usadas no cálculo.

## Casos de borda
- Ano incompleto no início do histórico → pesa mais numa estação; considerar só anos completos.
- Verão atravessa dois anos → a média é por estação, não por ano, e não é afetada.

## Riscos
- Mudar números públicos sem explicação gera dúvida; por isso o REQ-4.
- A consulta de avaliação varre a tabela diária; limitar com `MaxBytesBilled`.

## Dependências
- A avaliação não depende de outra spec.
- Se B for escolhida, a implementação é **bloqueada por** [[026-testes-dados-endpoints]].
- Relacionada: [[029-mart-sazonal]], que preserva o período atual até esta decisão.

## Decisões e pendências
Nada abaixo foi decidido. A recomendação é do rascunho. Ao resolver um item, trocar "PENDENTE" pela
resposta e a data.

### Decisões do responsável
| ID | Decisão | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | O resumo deve incluir 2021 a 2023? | Sim, se V1 confirmar anos completos | Implementação | **PENDENTE** |
| D2 | A home deve mostrar o período usado? | Sim, em qualquer caso | Implementação | **PENDENTE** |
| D3 | Qual o limite de bytes aprovado para a avaliação? | 1 GB | Início | **PENDENTE** |

### Verificações
| ID | A VERIFICAR | Como resolver | Bloqueia | Situação |
|---|---|---|---|---|
| V1 | O histórico de 2021 a 2023 ainda existe, e os anos estão completos? | Data mínima e contagem de dias por ano no mart diário | D1 | **PENDENTE, parcial** (2026-12-12): `/api/v1/ref/daily-meta` informa 2021-01-01 como primeira data. Falta a contagem de dias por ano |
| V2 | Quanto mudam as médias? | Comparação do REQ-2 | D1 | **PENDENTE** |
| V3 | Alguma ferramenta externa lê `dim_datas`? Um comentário do modelo cita o Looker Studio | Perguntar ao responsável ou consultar o histórico de jobs | Opção B | **PENDENTE** |

## Fora do escopo
- Desempenho do endpoint (spec 029).
- Recuperar ou importar histórico novo.

## Referências de código
- `dbt/models/marts/dim_datas.sql` — período e definição das estações.
- `dbt/models/marts/mart_climate__seasonal.sql` — junção que limita o período.
- `api/internal/handlers/temperatura.go` — leitura do mart.

## Ver também
- [[029-mart-sazonal]] — cálculo do resumo uma vez por carga.
