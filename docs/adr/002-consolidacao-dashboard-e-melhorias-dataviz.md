# ADR-002: Consolidação do Dashboard, Melhorias de DataViz e Higiene do Repositório

**Status:** Implementado  
**Data:** 2026-12-05  
**Escopo:** `api/`, `web/`, `.gitattributes`, `README.md`  
**Atualização:** a API foi migrada para Go na [ADR-003](003-migracao-ingestao-e-api-para-go.md). Os caminhos `api/app/...` citados abaixo equivalem hoje a `api/internal/...`.

---

## Contexto

Com a evolução incremental do dashboard, o menu chegou a 13 páginas com sobreposição entre painéis visuais e relatórios tabulares, além de dois gráficos com baixa legibilidade e código legado de arquiteturas pausadas (`airflow/` e `postgresql/`) poluindo o repositório e a distribuição de linguagens no GitHub.

---

## Decisões

### 1. Consolidação de 13 → 10 páginas sem quebrar URLs
- **`/relatorio-extremos` → integrado à Home (`/`)**: os 6 recordes estaduais dos últimos 30 dias agora abrem a página inicial como resumo executivo; `/relatorio-extremos` responde `308` para `/`.
- **`/relatorio-chuva-acumulada` → integrado a `/precipitacao`**: a tabela de chuva acumulada (Top 20 com dias de chuva e data do pico) foi incorporada abaixo dos gráficos de precipitação; `/relatorio-chuva-acumulada` responde `308` para `/precipitacao`.
- **`/relatorio-horario` → integrado a `/horario`**: adicionada a aba **Resumo & Extremos** ao lado dos gráficos horários; `/relatorio-horario` responde `308` para `/horario`.
- O submenu **Relatórios** fica focado em 3 relatórios consolidados de alta utilidade: *Relatório por Cidade*, *Consolidado Mensal* e *Por Macrorregião*.

### 2. Melhorias de visualização de dados e identidade visual
- **Precipitação — Pizza → Barra horizontal:** como dias secos representam a maioria absoluta da série, fatias de `Forte` e `Extrema` ficavam ilegíveis na pizza. A barra horizontal ordenada exibe contagem absoluta e percentual lado a lado.
- **Horário — 3 eixos Y → 2 painéis sincronizados:** o gráfico de padrão 24h foi dividido em dois grids ligados pelo mesmo `axisPointer` (superior: Temperatura + Umidade; inferior: Precipitação + Vento médio, aproveitando `avg_wind` já retornado pela API).
- **Mapa coroplético de SC + Altitude × Temperatura (`/temperatura`):** malha municipal simplificada do IBGE (120 KB, 295/295 reconciliada com `locations.csv`) servida estaticamente em `web/public/sc-municipios.geojson` — evita dependência externa em runtime e mantém o arquivo fora do bundle JS principal. O mesmo endpoint `/api/v1/temperatura/mapa` retorna `altitude_m` (populada via Open-Meteo Elevation API) para o scatter plot Altitude × Temperatura sem request adicional.
- **Exportação CSV e redesign visual:** botão de exportação CSV (UTF-8 com BOM) em `web/src/table.ts`, substituição integral de emojis por ícones SVG inline (`api/app/templates/_icons.html`), cards elevados e tema unificado ECharts Light/Dark (`web/src/ui.ts`).

### 3. Cache TTL curto para metadados de data na API
- `max_date()` e `min_date()` em `api/app/utils/bigquery.py` agora usam cache em memória com TTL configurável (`BIGQUERY_META_TTL_SECONDS`, padrão 300s), evitando 3–4 scans redundantes de `SELECT MAX(date)` no BigQuery a cada carregamento de página.

### 4. Higiene de portfólio
- Remoção definitiva dos diretórios pausados `airflow/` e `postgresql/`.
- Adição de `.gitattributes` para o GitHub Linguist classificar os modelos `dbt/**/*.sql` como SQL e ignorar lockfiles/documentação na barra de linguagens.
- Desacoplamento do domínio hardcoded nos links de compartilhamento (`window.location.origin`).

---

## Consequências

- Navegação mais enxuta e maior densidade informacional na Home, Precipitação e Horário.
- Compatibilidade preservada para links antigos via redirects `308`.
- Menor latência e menos queries repetidas de metadados no BigQuery.
- Repositório limpo e alinhado ao posicionamento de Analytics Engineering.
