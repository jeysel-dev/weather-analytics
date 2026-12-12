{{
    config(
        materialized = 'table',
        cluster_by   = ['date', 'mesoregion'],
        tags         = ['marts', 'daily', 'mesoregion']
    )
}}

/*
  mart_climate__mesoregion_daily (spec 028)
  -----------------------------------------
  Pré-agregação diária por macrorregião (8 linhas/dia em vez de 295).
  Guarda médias sem arredondamento e contagens de valores não nulos para
  permitir reagregação sem média de médias.
  Tabela derivada inteiramente de mart_climate__daily_facts — pode ser
  reconstruída a cada carga sem risco ao histórico.
*/

SELECT
    date,
    mesoregion,
    AVG(temp_avg_c)                 AS temp_avg_c,
    COUNT(temp_avg_c)               AS temp_avg_count,
    AVG(temp_anomaly_c)             AS temp_anomaly_c,
    COUNT(temp_anomaly_c)           AS temp_anomaly_count,
    AVG(precipitation_mm)           AS precipitation_mm,
    COUNT(precipitation_mm)         AS precipitation_count
FROM {{ ref('mart_climate__daily_facts') }}
GROUP BY date, mesoregion
