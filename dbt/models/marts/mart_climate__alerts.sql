{{
  config(
    materialized = 'table',
    schema = 'marts',
    partition_by = {
      "field": "date",
      "data_type": "date",
      "granularity": "month"
    },
    cluster_by = ["severity", "alert_type", "mesoregion"]
  )
}}

/*
  mart_climate__alerts
  ────────────────────
  Detecta eventos climáticos extremos por localização e data.
  Granularidade: 1 linha por (location_id, date, alert_type) — permite
  registrar múltiplos eventos simultâneos no mesmo dia (ex.: chuva intensa
  + rajadas de vento). Todos os limiares vêm das vars de dbt_project.yml.
*/

with facts as (
    select * from {{ ref('mart_climate__daily_facts') }}
),

expanded as (
    select
        f.date,
        f.year_month,
        f.location_id,
        f.city_name,
        f.state_name,
        f.region,
        f.mesoregion,
        a.alert_type,
        a.severity,
        f.temp_max_c,
        f.temp_min_c,
        f.temp_anomaly_c,
        f.precipitation_mm,
        f.wind_speed_max_kmh,
        f.uv_index_max,
        f._dbt_updated_at
    from facts f,
    unnest([
        struct(
            case
                when f.temp_max_c > {{ var('alert_extreme_heat_threshold') }} then 'extreme_heat'
            end as alert_type,
            case
                when f.temp_max_c > 45 then 'critical'
                else 'high'
            end as severity
        ),
        struct(
            case
                when f.temp_min_c < {{ var('alert_frost_threshold') }} then 'frost'
            end as alert_type,
            case
                when f.temp_min_c <= -2 then 'high'
                else 'medium'
            end as severity
        ),
        struct(
            case
                when f.precipitation_mm > {{ var('alert_heavy_rain_threshold') }} then 'heavy_rain'
            end as alert_type,
            case
                when f.precipitation_mm > 150 then 'critical'
                else 'high'
            end as severity
        ),
        struct(
            case
                when f.wind_speed_max_kmh > {{ var('alert_high_wind_threshold') }} then 'high_winds'
            end as alert_type,
            case
                when f.wind_speed_max_kmh > 120 then 'critical'
                else 'high'
            end as severity
        ),
        struct(
            case
                when f.uv_index_max >= {{ var('alert_extreme_uv_threshold') }} then 'extreme_uv'
            end as alert_type,
            'medium' as severity
        ),
        struct(
            case
                when f.temp_anomaly_c > {{ var('alert_heat_anomaly_threshold') }} then 'heat_anomaly'
            end as alert_type,
            case
                when f.temp_anomaly_c >= 8 then 'high'
                else 'medium'
            end as severity
        ),
        struct(
            case
                when f.temp_anomaly_c < {{ var('alert_cold_anomaly_threshold') }} then 'cold_anomaly'
            end as alert_type,
            case
                when f.temp_anomaly_c <= -8 then 'high'
                else 'medium'
            end as severity
        ),
        struct(
            case
                when f.precip_anomaly_mm > {{ var('alert_precip_anomaly_threshold') }} then 'precip_anomaly'
            end as alert_type,
            case
                when f.precip_anomaly_mm >= 60 then 'medium'
                else 'low'
            end as severity
        )
    ]) as a
    where a.alert_type is not null
)

select
    {{ dbt_utils.generate_surrogate_key(['location_id', 'date', 'alert_type']) }} as surrogate_key,
    date,
    year_month,
    location_id,
    city_name,
    state_name,
    region,
    mesoregion,
    alert_type,
    severity,
    temp_max_c,
    temp_min_c,
    temp_anomaly_c,
    precipitation_mm,
    wind_speed_max_kmh,
    uv_index_max,
    _dbt_updated_at
from expanded
order by date desc, severity desc
