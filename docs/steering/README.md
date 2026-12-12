# Ordem de leitura

Para quem vai implementar uma mudança neste repo — pessoa ou agente de IA —, a ordem
recomendada de leitura é:

1. [`docs/memory/constitution.md`](../memory/constitution.md): regras não-negociáveis.
2. [`docs/steering/weather-analytics.md`](weather-analytics.md): arquitetura em regime.
3. [`docs/specs/`](../specs/): specs numeradas, uma por mudança. A spec mais recente sobre
   um tema prevalece; as antigas ficam como histórico e podem citar tecnologias já substituídas
   (Streamlit, FastAPI, Python). Antes de criar uma spec, usar
   [`docs/specs/_template.md`](../specs/_template.md).

## Pendências

Specs com trabalho em aberto, na ordem sugerida. O detalhe fica na seção **Pendências** de cada uma.

| Spec | O que falta | Depende de |
|---|---|---|
| [037](../specs/037-schema-hostname-interno/spec.md) | Remover o hostname interno do campo `$schema` | — |
| [026](../specs/026-testes-dados-endpoints/spec.md) | Comparação de resultados contra o BigQuery e asserções de valor | — |
| [033](../specs/033-filtro-particao-relatorio-mensal/spec.md) | Medir bytes do relatório mensal | credencial do BigQuery |
| [031](../specs/031-relatorio-cidade-grouping-sets/spec.md) | Medir bytes e tempo do relatório por cidade | credencial do BigQuery |
| [028](../specs/028-mart-mesorregiao-dia/spec.md) | Medir bytes e criar o teste dbt das contagens | credencial do BigQuery |
| [029](../specs/029-mart-sazonal/spec.md) | Medir bytes e registrar a primeira data do mart | credencial do BigQuery |
| [032](../specs/032-readiness-bigquery/spec.md) | Definir quem monitora `/ready` e concluir os testes | — |
| [034](../specs/034-avaliacao-periodo-sazonal/spec.md) | Avaliar o período do resumo sazonal (rascunho) | credencial do BigQuery |
| [027](../specs/027-revisao-clustering/spec.md) | Avaliar o clustering dos marts (rascunho) | 026 |
| [030](../specs/030-avaliacao-particao-mensal-hourly/spec.md) | Avaliar a partição mensal de `hourly_facts` (rascunho) | 026 e 027 |

Para listar todos os itens:

```bash
grep -rn --include=spec.md -e '- \[ \] \*\*PENDENTE' docs/specs
```

## Histórico

O backlog de épicos e histórias de usuário foi a matéria-prima das specs e hoje está
arquivado, ainda visível em [`docs/archive/`](../archive/).
