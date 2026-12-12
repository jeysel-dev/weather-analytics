package handlers

import (
	"context"
	"fmt"
	"net/http"

	"cloud.google.com/go/bigquery"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel-dev/weather-analytics/api/internal/bq"
)

type ExtremoRow struct {
	Indicador string   `json:"indicador"`
	Valor     *float64 `json:"valor"`
	CityName  *string  `json:"city_name"`
	Date      *string  `json:"date"`
}

type RelatorioExtremosResponse struct {
	Rows []ExtremoRow `json:"rows"`
}

type relatorioExtremosInput struct {
	Dias int    `query:"dias" default:"30" minimum:"7" maximum:"365"`
	Meso string `query:"meso"`
}

type extremoRecBQ struct {
	CityName bigquery.NullString  `bigquery:"city_name"`
	Date     bigquery.NullDate    `bigquery:"date"`
	Valor    bigquery.NullFloat64 `bigquery:"valor"`
}

type extremosBQRow struct {
	MaiorTempMax   *extremoRecBQ `bigquery:"maior_temp_max"`
	MenorTempMin   *extremoRecBQ `bigquery:"menor_temp_min"`
	MaiorAmplitude *extremoRecBQ `bigquery:"maior_amplitude"`
	MaiorPrecip    *extremoRecBQ `bigquery:"maior_precip"`
	MaiorVento     *extremoRecBQ `bigquery:"maior_vento"`
	MaiorUV        *extremoRecBQ `bigquery:"maior_uv"`
}

func makeExtremoRow(label string, rec *extremoRecBQ) ExtremoRow {
	if rec == nil {
		return ExtremoRow{Indicador: label}
	}
	return ExtremoRow{
		Indicador: label,
		Valor:     bq.NullFloatPtr(rec.Valor),
		CityName:  bq.NullStrPtr(rec.CityName),
		Date:      bq.NullDatePtr(rec.Date),
	}
}

func (s *Service) registerRelatorioExtremos(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "relatorio-extremos-dados",
		Method:      http.MethodGet,
		Path:        "/api/v1/relatorio-extremos/dados",
		Summary:     "6 recordes climáticos estaduais na janela",
		Tags:        []string{"relatorio-extremos"},
	}, func(ctx context.Context, in *relatorioExtremosInput) (*struct{ Body RelatorioExtremosResponse }, error) {
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableDaily)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body RelatorioExtremosResponse }{Body: RelatorioExtremosResponse{Rows: []ExtremoRow{}}}, nil
		}
		clause, mesoParams, err := s.mesoFilter(ctx, in.Meso)
		if err != nil {
			return nil, err
		}
		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []extremosBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT
			  MAX_BY(STRUCT(city_name, date, ROUND(temp_max_c, 1) AS valor), temp_max_c)               AS maior_temp_max,
			  MIN_BY(STRUCT(city_name, date, ROUND(temp_min_c, 1) AS valor), temp_min_c)               AS menor_temp_min,
			  MAX_BY(STRUCT(city_name, date, ROUND(temp_amplitude_c, 1) AS valor), temp_amplitude_c)   AS maior_amplitude,
			  MAX_BY(STRUCT(city_name, date, ROUND(precipitation_mm, 1) AS valor), precipitation_mm)   AS maior_precip,
			  MAX_BY(STRUCT(city_name, date, ROUND(wind_speed_max_kmh, 1) AS valor), wind_speed_max_kmh) AS maior_vento,
			  MAX_BY(STRUCT(city_name, date, ROUND(uv_index_max, 1) AS valor), uv_index_max)           AS maior_uv
			FROM %s
			WHERE date >= DATE_SUB(@max_date, INTERVAL @dias DAY)
			  %s
		`, tbl, clause), mergeParams(map[string]any{"max_date": anchorDate, "dias": int64(in.Dias)}, mesoParams), &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando extremos", err)
		}

		var r extremosBQRow
		if len(rows) > 0 {
			r = rows[0]
		}
		out := []ExtremoRow{
			makeExtremoRow("Maior temperatura máxima (°C)", r.MaiorTempMax),
			makeExtremoRow("Menor temperatura mínima (°C)", r.MenorTempMin),
			makeExtremoRow("Maior amplitude térmica (°C)", r.MaiorAmplitude),
			makeExtremoRow("Maior precipitação em 24 h (mm)", r.MaiorPrecip),
			makeExtremoRow("Maior rajada de vento (km/h)", r.MaiorVento),
			makeExtremoRow("Maior índice UV", r.MaiorUV),
		}
		return &struct{ Body RelatorioExtremosResponse }{Body: RelatorioExtremosResponse{Rows: out}}, nil
	})
}
