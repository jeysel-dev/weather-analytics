# Avaliação de partição mensal em hourly_facts

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[x] draft  [ ] em implementação  [ ] implementado  [ ] arquivado  [x] com pendências

Rascunho de 2026-12-12 (stack Go 1.26), aguardando revisão humana. Spec **de avaliação**: o resultado é uma
decisão registrada, não uma mudança em produção.

## Pendências
- [ ] **PENDENTE:** Executar a avaliação e registrar a decisão. Bloqueada pela comparação da [[026-testes-dados-endpoints]] e posterior à [[027-revisao-clustering]].
- [ ] **PENDENTE:** Responder D1, D2 e V1 (ver a seção "Decisões e pendências").

## Resumo
Decidir, por medição, se `mart_climate__hourly_facts` deve trocar a partição diária por mensal.

> **AVISO:** não usar `--full-refresh`. A origem horária expira em ~450 dias
> (`ingest/internal/ingest/bigquery.go`) e o histórico completo existe só nesta tabela. Uma eventual mudança
> é feita por cópia e troca, conforme a [[027-revisao-clustering]].

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.

- **[V]** Partição diária por `date`; cluster `location_id, mesoregion`; `merge` limitado aos
  últimos 30 dias (`dbt/models/marts/mart_climate__hourly_facts.sql:1-18`).
- **[E]** 295 municípios × 24 horas = **7.080 linhas por dia**, ou ~212 mil por mês.

**[V] Consultas da aplicação:**

| Uso | Filtro de data | Efeito esperado da partição mensal [E] |
|---|---|---|
| `/horario/serie`, `/padrao-24h`, `/relatorio-horario` | 3 a 30 dias | **Pode ler mais:** 3 dias passam a ler 1 ou 2 meses |
| `/comparativo/dia-vs-historico` | 1 dia e 30 dias | **Pode ler mais** |
| Data máxima por município, `/datas-disponiveis`, `/horario/cidades` | Nenhum | Mesmos bytes; menos partições a abrir |
| `merge` diário | 30 dias | Pode ler até um mês a mais |

A partição diária é pequena demais para o que o BigQuery recomenda, mas hoje as consultas curtas se
beneficiam dela. A mudança **pode piorar** o custo, e o mínimo de 10 MB por tabela pode esconder a
diferença nos dois sentidos.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN a avaliação for executada, the system SHALL medir a tabela atual e uma cópia com
  partição mensal, com os mesmos dados e parâmetros.
- REQ-2: The system SHALL medir bytes processados, bytes faturados e tempo mediano de cinco
  execuções, sem cache, de cada uso da tabela acima.
- REQ-3: The system SHALL medir também a carga incremental nas duas versões, em dataset de teste.
- REQ-4: WHEN as medições terminarem, the system SHALL registrar a decisão nesta spec.
- REQ-5: IF a decisão for mudar, the system SHALL gerar uma spec de implementação própria.

### Não-funcionais
- REQ-6: The system SHALL não alterar a tabela de produção durante a avaliação.
- REQ-7: The system SHALL respeitar um limite de bytes aprovado antes de começar.

## Design
### Critério de decisão
Mudar para partição mensal **somente se todas** as condições forem verdadeiras:

1. Bytes faturados por mês, ponderados pelo uso real, caem **20% ou mais**.
2. Nenhuma consulta da aplicação fica mais de **20% mais lenta** na mediana.
3. Os bytes faturados da carga diária não aumentam mais de **10%**.

Caso contrário, **manter a partição diária** e arquivar esta spec com os números. Empate favorece
manter, porque a troca tem risco sobre o histórico.

### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| Medir em cópia com expiração automática | Medir só por `dry_run` | `dry_run` não mostra tempo nem o efeito real do cluster |
| Ponderar pelo uso real | Média simples das consultas | Uma consulta rara não deve decidir |
| Testar também o cluster indicado pela spec 027 | Variar tudo | Evita muitas combinações |

### Componentes afetados
- Nenhum em produção. Cria uma tabela temporária em dataset de teste.

### Impacto em contratos
- Nenhum em API, frontend ou consumidores externos.

## Critérios de aceite
- [ ] Tamanho da tabela, número de partições e data mais antiga registrados.
- [ ] Tabela de medições completa para as duas versões.
- [ ] Contagem de linhas da cópia igual à da original no momento da cópia.
- [ ] Critério aplicado e decisão escrita nesta spec.
- [ ] Tabela temporária removida ou com expiração confirmada.
- [ ] Custo total da avaliação registrado e dentro do limite.

## Casos de borda
- Janela que atravessa a virada do mês → medir de propósito; é o pior caso da partição mensal.
- Município sem dados recentes → a data máxima exige varrer mais.

## Riscos
- A cópia e as medições têm custo de consulta e armazenamento.
- Pouco uso real pode não permitir uma ponderação confiável; registrar a suposição usada.

## Dependências
- **Bloqueada por:** [[026-testes-dados-endpoints]], na parte que falta (comparação contra o
  BigQuery).
- Fazer depois da decisão da [[027-revisao-clustering]], para medir com as consultas finais.

## Decisões e pendências
Nada abaixo foi decidido. A recomendação é do rascunho. Ao resolver um item, trocar "PENDENTE" pela
resposta e a data.

### Decisões do responsável
| ID | Decisão | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | Qual o limite de bytes aprovado para a avaliação? | Definir após um `dry_run`, que não cobra; teto inicial sugerido de 10 GB | Início | **PENDENTE** |
| D2 | Os cortes de 20%, 20% e 10% são adequados? | Sim; fixar antes de medir | Início | **PENDENTE** |

### Verificações
| ID | A VERIFICAR | Como resolver | Bloqueia | Situação |
|---|---|---|---|---|
| V1 | Existe frequência real de uso por endpoint? | Histórico de jobs ou logs. Se não houver, usar pesos iguais e registrar isso | Condição 1 do critério | **PENDENTE** |

## Fora do escopo
- Executar a troca em produção.
- Mudar a retenção da origem ou a partição de `daily_facts`.

## Referências de código
- `dbt/models/marts/mart_climate__hourly_facts.sql` — modelo.
- `api/internal/handlers/horario.go`, `comparativo.go`, `relatorio_horario.go` — consultas.

## Ver também
- [[010-pagina-horario]] — regras das consultas horárias.
