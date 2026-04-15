
SELECT location_id, COUNT(*) as total
FROM `seu-projeto-gcp.weather_raw.open_meteo_daily`
GROUP BY location_id
ORDER BY location_id;