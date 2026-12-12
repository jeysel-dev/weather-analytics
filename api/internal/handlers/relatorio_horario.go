package handlers

import (
	"context"
	"fmt"
	"net/http"

	"cloud.google.com/go/bigquery"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel-dev/weather-analytics/api/internal/bq"
)

type ExtremoHorario struct {
	Indicador string   `json:"indicador"`
	Valor     *float64 `json:"valor"`
	Quando    *string  `json:"quando"`
}

type DiaHorario struct {
	Date        *string  `json:"date"`
	TempMin     *float64 `json:"temp_min"`
	TempAvg     *float64 `json:"temp_avg"`
	TempMax     *float64 `json:"temp_max"`
	HumidityMin *float64 `json:"humidity_min"`
	HumidityAvg *float64 `json:"humidity_avg"`
	HumidityMax *float64 `json:"humidity_max"`
	PrecipTotal *float64 `json:"precip_total"`
	WindMax     *float64 `json:"wind_max"`
}

type RelatorioHorarioResponse struct {
	MaxDate  *string          `json:"max_date"`
	Extremos []ExtremoHorario `json:"extremos"`
	Dias     []DiaHorario     `json:"dias"`
	Total    *DiaHorario      `json:"total"`
}

type relHorarioAggBQRow struct {
	TempMaxV    bigquery.NullFloat64 `bigquery:"temp_max_v"`
	TempMaxAt   bigquery.NullString  `bigquery:"temp_max_at"`
	TempMinV    bigquery.NullFloat64 `bigquery:"temp_min_v"`
	TempMinAt   bigquery.NullString  `bigquery:"temp_min_at"`
	HumMaxV     bigquery.NullFloat64 `bigquery:"hum_max_v"`
	HumMaxAt    bigquery.NullString  `bigquery:"hum_max_at"`
	HumMinV     bigquery.NullFloat64 `bigquery:"hum_min_v"`
	HumMinAt    bigquery.NullString  `bigquery:"hum_min_at"`
	PrecipMaxV  bigquery.NullFloat64 `bigquery:"precip_max_v"`
	PrecipMaxAt bigquery.NullString  `bigquery:"precip_max_at"`
	WindMaxV    bigquery.NullFloat64 `bigquery:"wind_max_v"`
	WindMaxAt   bigquery.NullString  `bigquery:"wind_max_at"`
	TempAvg     bigquery.NullFloat64 `bigquery:"temp_avg"`
	HumAvg      bigquery.NullFloat64 `bigquery:"hum_avg"`
	PrecipTotal bigquery.NullFloat64 `bigquery:"precip_total"`
}

type relHorarioDiaBQRow struct {
	Date        bigquery.NullDate    `bigquery:"date"`
	TempMin     bigquery.NullFloat64 `bigquery:"temp_min"`
	TempAvg     bigquery.NullFloat64 `bigquery:"temp_avg"`
	TempMax     bigquery.NullFloat64 `bigquery:"temp_max"`
	HumidityMin bigquery.NullFloat64 `bigquery:"humidity_min"`
	HumidityAvg bigquery.NullFloat64 `bigquery:"humidity_avg"`
	HumidityMax bigquery.NullFloat64 `bigquery:"humidity_max"`
	PrecipTotal bigquery.NullFloat64 `bigquery:"precip_total"`
	WindMax     bigquery.NullFloat64 `bigquery:"wind_max"`
}

func (s *Service) registerRelatorioHorario(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "relatorio-horario-dados",
		Method:      http.MethodGet,
		Path:        "/api/v1/relatorio-horario/dados",
		Summary:     "Extremos com instante e resumo diário a partir da série horária",
		Tags:        []string{"relatorio-horario"},
	}, func(ctx context.Context, in *horarioQueryInput) (*struct{ Body RelatorioHorarioResponse }, error) {
		if err := s.requireHourlyCity(ctx, in.City); err != nil {
			return nil, err
		}
		maxStr, maxDt, err := s.maxDateForHourly(ctx, in.City)
		if err != nil {
			return nil, err
		}
		if maxStr == nil {
			return &struct{ Body RelatorioHorarioResponse }{
				Body: RelatorioHorarioResponse{Extremos: []ExtremoHorario{}, Dias: []DiaHorario{}},
			}, nil
		}

		tbl, err := s.bq.Tbl(tableHourly, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		params := map[string]any{"city": in.City, "max_date": maxDt, "days": int64(in.Days)}

		var aggBQ []relHorarioAggBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT
			  ROUND(MAX(temperature_c), 1)         AS temp_max_v,
			  FORMAT_TIMESTAMP('%%d/%%m/%%Y %%Hh', MAX_BY(observed_at, temperature_c), 'America/Sao_Paulo')         AS temp_max_at,
			  ROUND(MIN(temperature_c), 1)         AS temp_min_v,
			  FORMAT_TIMESTAMP('%%d/%%m/%%Y %%Hh', MIN_BY(observed_at, temperature_c), 'America/Sao_Paulo')         AS temp_min_at,
			  ROUND(MAX(relative_humidity_pct), 1) AS hum_max_v,
			  FORMAT_TIMESTAMP('%%d/%%m/%%Y %%Hh', MAX_BY(observed_at, relative_humidity_pct), 'America/Sao_Paulo') AS hum_max_at,
			  ROUND(MIN(relative_humidity_pct), 1) AS hum_min_v,
			  FORMAT_TIMESTAMP('%%d/%%m/%%Y %%Hh', MIN_BY(observed_at, relative_humidity_pct), 'America/Sao_Paulo') AS hum_min_at,
			  ROUND(MAX(precipitation_mm), 1)      AS precip_max_v,
			  FORMAT_TIMESTAMP('%%d/%%m/%%Y %%Hh', MAX_BY(observed_at, precipitation_mm), 'America/Sao_Paulo')      AS precip_max_at,
			  ROUND(MAX(wind_speed_kmh), 1)        AS wind_max_v,
			  FORMAT_TIMESTAMP('%%d/%%m/%%Y %%Hh', MAX_BY(observed_at, wind_speed_kmh), 'America/Sao_Paulo')        AS wind_max_at,
			  ROUND(AVG(temperature_c), 1)         AS temp_avg,
			  ROUND(AVG(relative_humidity_pct), 1) AS hum_avg,
			  ROUND(SUM(precipitation_mm), 1)      AS precip_total
			FROM %s
			WHERE city_name = @city
			  AND date >= DATE_SUB(@max_date, INTERVAL @days DAY)
		`, tbl), params, &aggBQ); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando extremos horários", err)
		}

		var diasBQ []relHorarioDiaBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT
			  date,
			  ROUND(MIN(temperature_c), 1)         AS temp_min,
			  ROUND(AVG(temperature_c), 1)         AS temp_avg,
			  ROUND(MAX(temperature_c), 1)         AS temp_max,
			  ROUND(MIN(relative_humidity_pct), 1) AS humidity_min,
			  ROUND(AVG(relative_humidity_pct), 1) AS humidity_avg,
			  ROUND(MAX(relative_humidity_pct), 1) AS humidity_max,
			  ROUND(SUM(precipitation_mm), 1)      AS precip_total,
			  ROUND(MAX(wind_speed_kmh), 1)        AS wind_max
			FROM %s
			WHERE city_name = @city
			  AND date >= DATE_SUB(@max_date, INTERVAL @days DAY)
			GROUP BY date
			ORDER BY date
		`, tbl), params, &diasBQ); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando resumo diário horário", err)
		}

		var a relHorarioAggBQRow
		if len(aggBQ) > 0 {
			a = aggBQ[0]
		}
		extremos := []ExtremoHorario{
			{Indicador: "Maior temperatura (°C)", Valor: bq.NullFloatPtr(a.TempMaxV), Quando: bq.NullStrPtr(a.TempMaxAt)},
			{Indicador: "Menor temperatura (°C)", Valor: bq.NullFloatPtr(a.TempMinV), Quando: bq.NullStrPtr(a.TempMinAt)},
			{Indicador: "Maior umidade (%)", Valor: bq.NullFloatPtr(a.HumMaxV), Quando: bq.NullStrPtr(a.HumMaxAt)},
			{Indicador: "Menor umidade (%)", Valor: bq.NullFloatPtr(a.HumMinV), Quando: bq.NullStrPtr(a.HumMinAt)},
			{Indicador: "Maior precipitação em 1 h (mm)", Valor: bq.NullFloatPtr(a.PrecipMaxV), Quando: bq.NullStrPtr(a.PrecipMaxAt)},
			{Indicador: "Maior velocidade do vento (km/h)", Valor: bq.NullFloatPtr(a.WindMaxV), Quando: bq.NullStrPtr(a.WindMaxAt)},
		}

		dias := make([]DiaHorario, 0, len(diasBQ))
		for _, r := range diasBQ {
			dias = append(dias, DiaHorario{
				Date:        bq.NullDatePtr(r.Date),
				TempMin:     bq.NullFloatPtr(r.TempMin),
				TempAvg:     bq.NullFloatPtr(r.TempAvg),
				TempMax:     bq.NullFloatPtr(r.TempMax),
				HumidityMin: bq.NullFloatPtr(r.HumidityMin),
				HumidityAvg: bq.NullFloatPtr(r.HumidityAvg),
				HumidityMax: bq.NullFloatPtr(r.HumidityMax),
				PrecipTotal: bq.NullFloatPtr(r.PrecipTotal),
				WindMax:     bq.NullFloatPtr(r.WindMax),
			})
		}

		var total *DiaHorario
		if len(dias) > 0 {
			total = &DiaHorario{
				TempMin:     bq.NullFloatPtr(a.TempMinV),
				TempAvg:     bq.NullFloatPtr(a.TempAvg),
				TempMax:     bq.NullFloatPtr(a.TempMaxV),
				HumidityMin: bq.NullFloatPtr(a.HumMinV),
				HumidityAvg: bq.NullFloatPtr(a.HumAvg),
				HumidityMax: bq.NullFloatPtr(a.HumMaxV),
				PrecipTotal: bq.NullFloatPtr(a.PrecipTotal),
				WindMax:     bq.NullFloatPtr(a.WindMaxV),
			}
		}

		return &struct{ Body RelatorioHorarioResponse }{
			Body: RelatorioHorarioResponse{
				MaxDate:  maxStr,
				Extremos: extremos,
				Dias:     dias,
				Total:    total,
			},
		}, nil
	})
}
