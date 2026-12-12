package ingest

import "strings"

// DailyRecord representa uma linha NDJSON de weather_raw.open_meteo_daily.
type DailyRecord struct {
	LocationID       string   `json:"location_id"`
	Date             string   `json:"date"`
	Latitude         *float64 `json:"latitude"`
	Longitude        *float64 `json:"longitude"`
	Temperature2mMax *float64 `json:"temperature_2m_max"`
	Temperature2mMin *float64 `json:"temperature_2m_min"`
	PrecipitationSum *float64 `json:"precipitation_sum"`
	RainSum          *float64 `json:"rain_sum"`
	WindSpeed10mMax  *float64 `json:"wind_speed_10m_max"`
	Sunrise          *string  `json:"sunrise"`
	Sunset           *string  `json:"sunset"`
	UVIndexMax       *float64 `json:"uv_index_max"`
	ExtractedAt      string   `json:"_extracted_at"`
}

// HourlyRecord representa uma linha NDJSON de weather_raw.open_meteo_hourly.
type HourlyRecord struct {
	LocationID         string   `json:"location_id"`
	Timestamp          string   `json:"timestamp"`
	Latitude           *float64 `json:"latitude"`
	Longitude          *float64 `json:"longitude"`
	Elevation          *float64 `json:"elevation"`
	Timezone           *string  `json:"timezone"`
	Temperature2m      *float64 `json:"temperature_2m"`
	RelativeHumidity2m *int64   `json:"relative_humidity_2m"`
	Precipitation      *float64 `json:"precipitation"`
	WindSpeed10m       *float64 `json:"wind_speed_10m"`
	WindDirection10m   *int64   `json:"wind_direction_10m"`
	SurfacePressure    *float64 `json:"surface_pressure"`
	CloudCover         *int64   `json:"cloud_cover"`
	Visibility         *float64 `json:"visibility"`
	WeatherCode        *int64   `json:"weather_code"`
	ExtractedAt        string   `json:"_extracted_at"`
}

// NormTS normaliza strings de datetime Open-Meteo para formato TIMESTAMP aceito pelo BigQuery.
func NormTS(s *string) *string {
	if s == nil {
		return nil
	}
	v := NormTSString(*s)
	return &v
}

// NormTSString normaliza uma string não-nula de datetime ("YYYY-MM-DDTHH:MM" -> "YYYY-MM-DD HH:MM:00").
func NormTSString(s string) string {
	if len(s) == 16 {
		s += ":00"
	}
	return strings.Replace(s, "T", " ", 1)
}

func atFloat(slice []*float64, i int) *float64 {
	if i < len(slice) {
		return slice[i]
	}
	return nil
}

func atInt(slice []*int64, i int) *int64 {
	if i < len(slice) {
		return slice[i]
	}
	return nil
}

func atStr(slice []*string, i int) *string {
	if i < len(slice) {
		return slice[i]
	}
	return nil
}

// FlattenDaily achata o payload diário de uma localidade em registros prontos para o BigQuery.
func FlattenDaily(raw ForecastPayload, locationID, extractedAt string) []DailyRecord {
	dates := raw.Daily.Time
	out := make([]DailyRecord, 0, len(dates))
	for i, d := range dates {
		out = append(out, DailyRecord{
			LocationID:       locationID,
			Date:             d,
			Latitude:         raw.Latitude,
			Longitude:        raw.Longitude,
			Temperature2mMax: atFloat(raw.Daily.Temperature2mMax, i),
			Temperature2mMin: atFloat(raw.Daily.Temperature2mMin, i),
			PrecipitationSum: atFloat(raw.Daily.PrecipitationSum, i),
			RainSum:          atFloat(raw.Daily.RainSum, i),
			WindSpeed10mMax:  atFloat(raw.Daily.WindSpeed10mMax, i),
			Sunrise:          NormTS(atStr(raw.Daily.Sunrise, i)),
			Sunset:           NormTS(atStr(raw.Daily.Sunset, i)),
			UVIndexMax:       atFloat(raw.Daily.UVIndexMax, i),
			ExtractedAt:      extractedAt,
		})
	}
	return out
}

// FlattenHourly achata o payload horário de uma localidade em registros prontos para o BigQuery.
func FlattenHourly(raw ForecastPayload, locationID, extractedAt string) []HourlyRecord {
	times := raw.Hourly.Time
	out := make([]HourlyRecord, 0, len(times))
	for i, ts := range times {
		out = append(out, HourlyRecord{
			LocationID:         locationID,
			Timestamp:          NormTSString(ts),
			Latitude:           raw.Latitude,
			Longitude:          raw.Longitude,
			Elevation:          raw.Elevation,
			Timezone:           raw.Timezone,
			Temperature2m:      atFloat(raw.Hourly.Temperature2m, i),
			RelativeHumidity2m: atInt(raw.Hourly.RelativeHumidity2m, i),
			Precipitation:      atFloat(raw.Hourly.Precipitation, i),
			WindSpeed10m:       atFloat(raw.Hourly.WindSpeed10m, i),
			WindDirection10m:   atInt(raw.Hourly.WindDirection10m, i),
			SurfacePressure:    atFloat(raw.Hourly.SurfacePressure, i),
			CloudCover:         atInt(raw.Hourly.CloudCover, i),
			Visibility:         atFloat(raw.Hourly.Visibility, i),
			WeatherCode:        atInt(raw.Hourly.WeatherCode, i),
			ExtractedAt:        extractedAt,
		})
	}
	return out
}
