package handlers

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"cloud.google.com/go/bigquery"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel-dev/weather-analytics/api/internal/bq"
)

type HorarioSerieRow struct {
	ObservedAt          time.Time `json:"observed_at"`
	TemperatureC        *float64  `json:"temperature_c"`
	RelativeHumidityPct *float64  `json:"relative_humidity_pct"`
	WindSpeedKmh        *float64  `json:"wind_speed_kmh"`
	PrecipitationMM     *float64  `json:"precipitation_mm"`
}

type HorarioSerieResponse struct {
	MaxDate *string           `json:"max_date"`
	Rows    []HorarioSerieRow `json:"rows"`
}

type Padrao24hRow struct {
	Hour         int64    `json:"hour"`
	AvgTemp      *float64 `json:"avg_temp"`
	AvgHumidity  *float64 `json:"avg_humidity"`
	AvgWind      *float64 `json:"avg_wind"`
	AvgPrecipDia *float64 `json:"avg_precip_dia"`
}

type Padrao24hResponse struct {
	Rows []Padrao24hRow `json:"rows"`
}

type horarioQueryInput struct {
	City string `query:"city" required:"true" minLength:"1"`
	Days int    `query:"days" default:"7" minimum:"3" maximum:"30"`
}

type horarioSerieBQRow struct {
	ObservedAt          time.Time            `bigquery:"observed_at"`
	TemperatureC        bigquery.NullFloat64 `bigquery:"temperature_c"`
	RelativeHumidityPct bigquery.NullFloat64 `bigquery:"relative_humidity_pct"`
	WindSpeedKmh        bigquery.NullFloat64 `bigquery:"wind_speed_kmh"`
	PrecipitationMM     bigquery.NullFloat64 `bigquery:"precipitation_mm"`
}

type padrao24hBQRow struct {
	Hour         int64                `bigquery:"hour"`
	AvgTemp      bigquery.NullFloat64 `bigquery:"avg_temp"`
	AvgHumidity  bigquery.NullFloat64 `bigquery:"avg_humidity"`
	AvgWind      bigquery.NullFloat64 `bigquery:"avg_wind"`
	AvgPrecipDia bigquery.NullFloat64 `bigquery:"avg_precip_dia"`
}

func (s *Service) getHourlyCidadesList(ctx context.Context) ([]string, error) {
	s.refMu.RLock()
	if s.hourlyCities != nil {
		out := append([]string(nil), s.hourlyCities...)
		s.refMu.RUnlock()
		return out, nil
	}
	s.refMu.RUnlock()

	tbl, err := s.bq.Tbl(tableHourly, false)
	if err != nil {
		return nil, err
	}
	var rows []cityNameRow
	sql := fmt.Sprintf(`
		SELECT DISTINCT city_name
		FROM %s
		WHERE city_name IS NOT NULL
		ORDER BY city_name
	`, tbl)
	if err := s.bq.QueryInto(ctx, sql, nil, &rows); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.CityName)
	}
	s.refMu.Lock()
	s.hourlyCities = out
	s.refMu.Unlock()
	return append([]string(nil), out...), nil
}

func (s *Service) registerHorario(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "horario-cidades",
		Method:      http.MethodGet,
		Path:        "/api/v1/horario/cidades",
		Summary:     "Municípios com dados horários",
		Tags:        []string{"horario"},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []string }, error) {
		list, err := s.getHourlyCidadesList(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro consultando cidades horárias", err)
		}
		return &struct{ Body []string }{Body: list}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "horario-serie",
		Method:      http.MethodGet,
		Path:        "/api/v1/horario/serie",
		Summary:     "Série horária de temperatura, umidade, vento e chuva",
		Tags:        []string{"horario"},
	}, func(ctx context.Context, in *horarioQueryInput) (*struct{ Body HorarioSerieResponse }, error) {
		if err := s.requireHourlyCity(ctx, in.City); err != nil {
			return nil, err
		}
		maxStr, maxDt, err := s.maxDateForHourly(ctx, in.City)
		if err != nil {
			return nil, err
		}
		if maxStr == nil {
			return &struct{ Body HorarioSerieResponse }{Body: HorarioSerieResponse{MaxDate: nil, Rows: []HorarioSerieRow{}}}, nil
		}
		tbl, err := s.bq.Tbl(tableHourly, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []horarioSerieBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT observed_at, temperature_c, relative_humidity_pct,
			       wind_speed_kmh, precipitation_mm
			FROM %s
			WHERE city_name = @city
			  AND date >= DATE_SUB(@max_date, INTERVAL @days DAY)
			ORDER BY observed_at
		`, tbl), map[string]any{"city": in.City, "max_date": maxDt, "days": int64(in.Days)}, &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando série horária", err)
		}
		out := make([]HorarioSerieRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, HorarioSerieRow{
				ObservedAt:          r.ObservedAt.UTC(),
				TemperatureC:        bq.NullFloatPtr(r.TemperatureC),
				RelativeHumidityPct: bq.NullFloatPtr(r.RelativeHumidityPct),
				WindSpeedKmh:        bq.NullFloatPtr(r.WindSpeedKmh),
				PrecipitationMM:     bq.NullFloatPtr(r.PrecipitationMM),
			})
		}
		return &struct{ Body HorarioSerieResponse }{Body: HorarioSerieResponse{MaxDate: maxStr, Rows: out}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "horario-padrao-24h",
		Method:      http.MethodGet,
		Path:        "/api/v1/horario/padrao-24h",
		Summary:     "Perfil médio das 24 horas do dia",
		Tags:        []string{"horario"},
	}, func(ctx context.Context, in *horarioQueryInput) (*struct{ Body Padrao24hResponse }, error) {
		if err := s.requireHourlyCity(ctx, in.City); err != nil {
			return nil, err
		}
		maxStr, maxDt, err := s.maxDateForHourly(ctx, in.City)
		if err != nil {
			return nil, err
		}
		if maxStr == nil {
			return &struct{ Body Padrao24hResponse }{Body: Padrao24hResponse{Rows: []Padrao24hRow{}}}, nil
		}
		tbl, err := s.bq.Tbl(tableHourly, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []padrao24hBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT
			  hour,
			  ROUND(AVG(temperature_c), 1)         AS avg_temp,
			  ROUND(AVG(relative_humidity_pct), 1) AS avg_humidity,
			  ROUND(AVG(wind_speed_kmh), 1)        AS avg_wind,
			  ROUND(SUM(precipitation_mm) / NULLIF(COUNT(DISTINCT date), 0), 2) AS avg_precip_dia
			FROM %s
			WHERE city_name = @city
			  AND date >= DATE_SUB(@max_date, INTERVAL @days DAY)
			GROUP BY hour
			ORDER BY hour
		`, tbl), map[string]any{"city": in.City, "max_date": maxDt, "days": int64(in.Days)}, &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando padrão 24h", err)
		}
		out := make([]Padrao24hRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, Padrao24hRow{
				Hour:         r.Hour,
				AvgTemp:      bq.NullFloatPtr(r.AvgTemp),
				AvgHumidity:  bq.NullFloatPtr(r.AvgHumidity),
				AvgWind:      bq.NullFloatPtr(r.AvgWind),
				AvgPrecipDia: bq.NullFloatPtr(r.AvgPrecipDia),
			})
		}
		return &struct{ Body Padrao24hResponse }{Body: Padrao24hResponse{Rows: out}}, nil
	})
}
