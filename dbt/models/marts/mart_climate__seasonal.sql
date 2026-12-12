{{
    config(
        materialized = 'table',
        tags         = ['marts', 'seasonal']
    )
}}

/*
  mart_climate__seasonal (spec 029)
  ---------------------------------
  Resumo climático histórico por estação do ano (Hemisfério Sul),
  calculado uma vez por carga do pipeline a partir de mart_climate__daily_facts
  e dim_datas (até 4 linhas). Preserva o período atual de dim_datas até
  decisão da spec 034.
*/

SELECT
    d.estacao,
    ROUND(AVG(f.temp_max_c), 1)       AS temp_max_media,
    ROUND(AVG(f.temp_avg_c), 1)       AS temp_media,
    ROUND(AVG(f.temp_min_c), 1)       AS temp_min_media,
    ROUND(AVG(f.temp_amplitude_c), 1) AS amplitude_media,
    ROUND(AVG(f.precipitation_mm), 2) AS precip_media_dia,
    MIN(f.date)                       AS first_date,
    MAX(f.date)                       AS last_date,
    COUNT(DISTINCT f.date)            AS days_count
FROM {{ ref('mart_climate__daily_facts') }} f
INNER JOIN {{ ref('dim_datas') }} d
    ON f.date = d.dt_data
GROUP BY d.estacao
