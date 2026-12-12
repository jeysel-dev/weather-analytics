package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"cloud.google.com/go/bigquery"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel-dev/weather-analytics/api/internal/bq"
)

type ComparativoSerieRow struct {
	Date     string   `json:"date"`
	CityName string   `json:"city_name"`
	Valor    *float64 `json:"valor"`
}

type ResumoCidade struct {
	CityName string   `json:"city_name"`
	Min      *float64 `json:"min"`
	Max      *float64 `json:"max"`
	Mean     *float64 `json:"mean"`
}

type CidadesSerieResponse struct {
	Rows   []ComparativoSerieRow `json:"rows"`
	Resumo []ResumoCidade        `json:"resumo"`
}

type ChuvaHeatmapRow struct {
	Date            string   `json:"date"`
	CityName        string   `json:"city_name"`
	PrecipitationMM *float64 `json:"precipitation_mm"`
}

type ChuvaHeatmapResponse struct {
	Rows []ChuvaHeatmapRow `json:"rows"`
}

type DatasDisponiveisResponse struct {
	Dates []string `json:"dates"`
}

type PerfilHoraRow struct {
	Hour     int64    `json:"hour"`
	Temp     *float64 `json:"temp"`
	Humidity *float64 `json:"humidity"`
}

type HistHoraRow struct {
	Hour        int64    `json:"hour"`
	AvgTemp     *float64 `json:"avg_temp"`
	AvgHumidity *float64 `json:"avg_humidity"`
}

type DesvioResumo struct {
	Medio  *float64 `json:"medio"`
	Maximo *float64 `json:"maximo"`
	Minimo *float64 `json:"minimo"`
}

type DiaVsHistoricoResponse struct {
	Atual     []PerfilHoraRow `json:"atual"`
	Historico []HistHoraRow   `json:"historico"`
	Desvio    *DesvioResumo   `json:"desvio"`
}

type cidadesSerieInput struct {
	Cities []string `query:"cities" required:"true"`
	Metric string   `query:"metric" default:"temp_max" enum:"temp_max,temp_min,temp_avg,precip"`
	Days   int      `query:"days" default:"30" minimum:"7" maximum:"180"`
}

func (in *cidadesSerieInput) Resolve(ctx huma.Context) []error {
	if repeated := extractRepeatedQuery(ctx.URL(), "cities"); len(repeated) > 0 {
		in.Cities = repeated
	}
	return nil
}

type chuvaHeatmapInput struct {
	Meso string `query:"meso" required:"true" minLength:"1"`
	Days int    `query:"days" default:"30" minimum:"14" maximum:"60"`
}

type datasDisponiveisInput struct {
	City string `query:"city" required:"true" minLength:"1"`
}

type diaVsHistoricoInput struct {
	City string `query:"city" required:"true" minLength:"1"`
	Date string `query:"date" required:"true" pattern:"^\\d{4}-\\d{2}-\\d{2}$"`
}

type cmpSerieBQRow struct {
	Date     bigquery.NullDate    `bigquery:"date"`
	CityName string               `bigquery:"city_name"`
	Valor    bigquery.NullFloat64 `bigquery:"valor"`
}

type chuvaHeatmapBQRow struct {
	Date            bigquery.NullDate    `bigquery:"date"`
	CityName        string               `bigquery:"city_name"`
	PrecipitationMM bigquery.NullFloat64 `bigquery:"precipitation_mm"`
}

type dateOnlyBQRow struct {
	Date bigquery.NullDate `bigquery:"date"`
}

type perfilHoraBQRow struct {
	Hour     int64                `bigquery:"hour"`
	Temp     bigquery.NullFloat64 `bigquery:"temp"`
	Humidity bigquery.NullFloat64 `bigquery:"humidity"`
}

type histHoraBQRow struct {
	Hour        int64                `bigquery:"hour"`
	AvgTemp     bigquery.NullFloat64 `bigquery:"avg_temp"`
	AvgHumidity bigquery.NullFloat64 `bigquery:"avg_humidity"`
}

var metricCols = map[string]string{
	"temp_max": "temp_max_c",
	"temp_min": "temp_min_c",
	"temp_avg": "temp_avg_c",
	"precip":   "precipitation_mm",
}

func (s *Service) registerComparativo(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "comparativo-cidades-serie",
		Method:      http.MethodGet,
		Path:        "/api/v1/comparativo/cidades-serie",
		Summary:     "Série temporal comparativa entre 2 ou 3 municípios",
		Tags:        []string{"comparativo"},
	}, func(ctx context.Context, in *cidadesSerieInput) (*struct{ Body CidadesSerieResponse }, error) {
		if len(in.Cities) < 2 || len(in.Cities) > 3 {
			return nil, huma.Error422UnprocessableEntity("Informe 2 ou 3 municípios.")
		}
		for _, city := range in.Cities {
			if err := s.requireCidade(ctx, city); err != nil {
				return nil, err
			}
		}
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableDaily)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body CidadesSerieResponse }{
				Body: CidadesSerieResponse{Rows: []ComparativoSerieRow{}, Resumo: []ResumoCidade{}},
			}, nil
		}

		col := metricCols[in.Metric]
		placeholders := make([]string, len(in.Cities))
		params := map[string]any{"max_date": anchorDate, "days": int64(in.Days)}
		for i, c := range in.Cities {
			key := fmt.Sprintf("c%d", i)
			placeholders[i] = "@" + key
			params[key] = c
		}

		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []cmpSerieBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT date, city_name, ROUND(%s, 1) AS valor
			FROM %s
			WHERE city_name IN (%s)
			  AND date >= DATE_SUB(@max_date, INTERVAL @days DAY)
			ORDER BY date, city_name
		`, col, tbl, strings.Join(placeholders, ", ")), params, &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando série comparativa", err)
		}

		outRows := make([]ComparativoSerieRow, 0, len(rows))
		for _, r := range rows {
			outRows = append(outRows, ComparativoSerieRow{
				Date:     r.Date.Date.String(),
				CityName: r.CityName,
				Valor:    bq.NullFloatPtr(r.Valor),
			})
		}

		seen := make(map[string]bool, len(in.Cities))
		resumo := make([]ResumoCidade, 0, len(in.Cities))
		for _, city := range in.Cities {
			if seen[city] {
				continue
			}
			seen[city] = true
			var vals []float64
			for _, r := range outRows {
				if r.CityName == city && r.Valor != nil {
					vals = append(vals, *r.Valor)
				}
			}
			if len(vals) > 0 {
				minV, maxV, sumV := vals[0], vals[0], 0.0
				for _, v := range vals {
					if v < minV {
						minV = v
					}
					if v > maxV {
						maxV = v
					}
					sumV += v
				}
				minR := round1(minV)
				maxR := round1(maxV)
				meanR := round1(sumV / float64(len(vals)))
				resumo = append(resumo, ResumoCidade{
					CityName: city,
					Min:      &minR,
					Max:      &maxR,
					Mean:     &meanR,
				})
			}
		}
		return &struct{ Body CidadesSerieResponse }{Body: CidadesSerieResponse{Rows: outRows, Resumo: resumo}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "comparativo-chuva-heatmap",
		Method:      http.MethodGet,
		Path:        "/api/v1/comparativo/chuva-heatmap",
		Summary:     "Mapa de calor de chuva diária por município numa mesorregião",
		Tags:        []string{"comparativo"},
	}, func(ctx context.Context, in *chuvaHeatmapInput) (*struct{ Body ChuvaHeatmapResponse }, error) {
		if err := s.requireMeso(ctx, in.Meso); err != nil {
			return nil, err
		}
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableDaily)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body ChuvaHeatmapResponse }{Body: ChuvaHeatmapResponse{Rows: []ChuvaHeatmapRow{}}}, nil
		}
		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []chuvaHeatmapBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT date, city_name, ROUND(SUM(precipitation_mm), 1) AS precipitation_mm
			FROM %s
			WHERE mesoregion = @meso
			  AND date >= DATE_SUB(@max_date, INTERVAL @days DAY)
			GROUP BY date, city_name
			ORDER BY city_name, date
		`, tbl), map[string]any{"meso": in.Meso, "max_date": anchorDate, "days": int64(in.Days)}, &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando heatmap chuva", err)
		}
		out := make([]ChuvaHeatmapRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, ChuvaHeatmapRow{
				Date:            r.Date.Date.String(),
				CityName:        r.CityName,
				PrecipitationMM: bq.NullFloatPtr(r.PrecipitationMM),
			})
		}
		return &struct{ Body ChuvaHeatmapResponse }{Body: ChuvaHeatmapResponse{Rows: out}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "comparativo-datas-disponiveis",
		Method:      http.MethodGet,
		Path:        "/api/v1/comparativo/datas-disponiveis",
		Summary:     "Últimas 60 datas com dado horário de um município",
		Tags:        []string{"comparativo"},
	}, func(ctx context.Context, in *datasDisponiveisInput) (*struct{ Body DatasDisponiveisResponse }, error) {
		if err := s.requireCidade(ctx, in.City); err != nil {
			return nil, err
		}
		tbl, err := s.bq.Tbl(tableHourly, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []dateOnlyBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT DISTINCT date
			FROM %s
			WHERE city_name = @city
			ORDER BY date DESC
			LIMIT 60
		`, tbl), map[string]any{"city": in.City}, &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando datas disponíveis", err)
		}
		dates := make([]string, 0, len(rows))
		for _, r := range rows {
			if r.Date.Valid {
				dates = append(dates, r.Date.Date.String())
			}
		}
		return &struct{ Body DatasDisponiveisResponse }{Body: DatasDisponiveisResponse{Dates: dates}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "comparativo-dia-vs-historico",
		Method:      http.MethodGet,
		Path:        "/api/v1/comparativo/dia-vs-historico",
		Summary:     "Perfil horário do dia selecionado versus média dos 30 dias anteriores",
		Tags:        []string{"comparativo"},
	}, func(ctx context.Context, in *diaVsHistoricoInput) (*struct{ Body DiaVsHistoricoResponse }, error) {
		if err := s.requireCidade(ctx, in.City); err != nil {
			return nil, err
		}
		targetDate, err := bq.ParseCivilDate(in.Date)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity("Data inválida.")
		}
		tbl, err := s.bq.Tbl(tableHourly, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		params := map[string]any{"city": in.City, "date": targetDate}

		var atualBQ []perfilHoraBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT hour,
			       ROUND(AVG(temperature_c), 1)         AS temp,
			       ROUND(AVG(relative_humidity_pct), 1) AS humidity
			FROM %s
			WHERE city_name = @city AND date = @date
			GROUP BY hour
			ORDER BY hour
		`, tbl), params, &atualBQ); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando perfil do dia", err)
		}

		var histBQ []histHoraBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT hour,
			       ROUND(AVG(temperature_c), 1)         AS avg_temp,
			       ROUND(AVG(relative_humidity_pct), 1) AS avg_humidity
			FROM %s
			WHERE city_name = @city
			  AND date >= DATE_SUB(@date, INTERVAL 30 DAY)
			  AND date <  @date
			GROUP BY hour
			ORDER BY hour
		`, tbl), params, &histBQ); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando histórico 30d", err)
		}

		atual := make([]PerfilHoraRow, 0, len(atualBQ))
		for _, r := range atualBQ {
			atual = append(atual, PerfilHoraRow{
				Hour:     r.Hour,
				Temp:     bq.NullFloatPtr(r.Temp),
				Humidity: bq.NullFloatPtr(r.Humidity),
			})
		}
		hist := make([]HistHoraRow, 0, len(histBQ))
		histMap := make(map[int64]*float64, len(histBQ))
		for _, r := range histBQ {
			at := bq.NullFloatPtr(r.AvgTemp)
			hist = append(hist, HistHoraRow{
				Hour:        r.Hour,
				AvgTemp:     at,
				AvgHumidity: bq.NullFloatPtr(r.AvgHumidity),
			})
			histMap[r.Hour] = at
		}

		var desvio *DesvioResumo
		if len(atual) > 0 && len(hist) > 0 {
			var diffs []float64
			for _, a := range atual {
				ht := histMap[a.Hour]
				if a.Temp != nil && ht != nil {
					diffs = append(diffs, round1(*a.Temp-*ht))
				}
			}
			if len(diffs) > 0 {
				minD, maxD, sumD := diffs[0], diffs[0], 0.0
				for _, d := range diffs {
					if d < minD {
						minD = d
					}
					if d > maxD {
						maxD = d
					}
					sumD += d
				}
				med := round1(sumD / float64(len(diffs)))
				desvio = &DesvioResumo{
					Medio:  &med,
					Maximo: &maxD,
					Minimo: &minD,
				}
			}
		}

		return &struct{ Body DiaVsHistoricoResponse }{
			Body: DiaVsHistoricoResponse{Atual: atual, Historico: hist, Desvio: desvio},
		}, nil
	})
}
