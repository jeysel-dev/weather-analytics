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

type RelatorioDiaRow struct {
	Date            string   `json:"date"`
	CityName        string   `json:"city_name"`
	TempMaxC        *float64 `json:"temp_max_c"`
	TempMinC        *float64 `json:"temp_min_c"`
	PrecipitationMM *float64 `json:"precipitation_mm"`
	WindSpeedMaxKmh *float64 `json:"wind_speed_max_kmh"`
}

type RelatorioSubtotalRow struct {
	CityName        string   `json:"city_name"`
	TempMaxima      *float64 `json:"temp_maxima"`
	TempMaximaMedia *float64 `json:"temp_maxima_media"`
	TempMinima      *float64 `json:"temp_minima"`
	TempMinimaMedia *float64 `json:"temp_minima_media"`
	PrecipAcumulada *float64 `json:"precip_acumulada"`
	VentoMaximo     *float64 `json:"vento_maximo"`
}

type RelatorioCidadeResponse struct {
	Dias       []RelatorioDiaRow      `json:"dias"`
	Subtotais  []RelatorioSubtotalRow `json:"subtotais"`
	TotalGeral *RelatorioSubtotalRow  `json:"total_geral"`
}

type relatorioCidadeInput struct {
	Cidades []string `query:"cidades" required:"true"`
	Inicio  string   `query:"inicio" required:"true" pattern:"^\\d{4}-\\d{2}-\\d{2}$"`
	Fim     string   `query:"fim" required:"true" pattern:"^\\d{4}-\\d{2}-\\d{2}$"`
}

func (in *relatorioCidadeInput) Resolve(ctx huma.Context) []error {
	if repeated := extractRepeatedQuery(ctx.URL(), "cidades"); len(repeated) > 0 {
		in.Cidades = repeated
	}
	return nil
}

type relDiaBQRow struct {
	CityName        string               `bigquery:"city_name"`
	Date            bigquery.NullDate    `bigquery:"date"`
	TempMaxC        bigquery.NullFloat64 `bigquery:"temp_max_c"`
	TempMinC        bigquery.NullFloat64 `bigquery:"temp_min_c"`
	PrecipitationMM bigquery.NullFloat64 `bigquery:"precipitation_mm"`
	WindSpeedMaxKmh bigquery.NullFloat64 `bigquery:"wind_speed_max_kmh"`
}

type relSubBQRow struct {
	CityName        string               `bigquery:"city_name"`
	TempMaxima      bigquery.NullFloat64 `bigquery:"temp_maxima"`
	TempMaximaMedia bigquery.NullFloat64 `bigquery:"temp_maxima_media"`
	TempMinima      bigquery.NullFloat64 `bigquery:"temp_minima"`
	TempMinimaMedia bigquery.NullFloat64 `bigquery:"temp_minima_media"`
	PrecipAcumulada bigquery.NullFloat64 `bigquery:"precip_acumulada"`
	VentoMaximo     bigquery.NullFloat64 `bigquery:"vento_maximo"`
}

type relTotalBQRow struct {
	TempMaxima      bigquery.NullFloat64 `bigquery:"temp_maxima"`
	TempMaximaMedia bigquery.NullFloat64 `bigquery:"temp_maxima_media"`
	TempMinima      bigquery.NullFloat64 `bigquery:"temp_minima"`
	TempMinimaMedia bigquery.NullFloat64 `bigquery:"temp_minima_media"`
	PrecipAcumulada bigquery.NullFloat64 `bigquery:"precip_acumulada"`
	VentoMaximo     bigquery.NullFloat64 `bigquery:"vento_maximo"`
}

const relCidadeAggSQL = `
	ROUND(MAX(temp_max_c), 1)         AS temp_maxima,
	ROUND(AVG(temp_max_c), 1)         AS temp_maxima_media,
	ROUND(MIN(temp_min_c), 1)         AS temp_minima,
	ROUND(AVG(temp_min_c), 1)         AS temp_minima_media,
	ROUND(SUM(precipitation_mm), 1)   AS precip_acumulada,
	ROUND(MAX(wind_speed_max_kmh), 1) AS vento_maximo
`

func (s *Service) registerRelatorioCidade(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "relatorio-cidade-dados",
		Method:      http.MethodGet,
		Path:        "/api/v1/relatorio-cidade/dados",
		Summary:     "Relatório tabular por cidade com subtotais e total geral",
		Tags:        []string{"relatorio-cidade"},
	}, func(ctx context.Context, in *relatorioCidadeInput) (*struct{ Body RelatorioCidadeResponse }, error) {
		if len(in.Cidades) == 0 {
			return nil, huma.Error422UnprocessableEntity("Informe ao menos uma cidade.")
		}
		inicioDate, err := bq.ParseCivilDate(in.Inicio)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity("`inicio` inválido.")
		}
		fimDate, err := bq.ParseCivilDate(in.Fim)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity("`fim` inválido.")
		}
		if inicioDate.After(fimDate) {
			return nil, huma.Error422UnprocessableEntity("`inicio` posterior a `fim`.")
		}
		for _, city := range in.Cidades {
			if err := s.requireCidade(ctx, city); err != nil {
				return nil, err
			}
		}

		placeholders := make([]string, len(in.Cidades))
		params := map[string]any{"inicio": inicioDate, "fim": fimDate}
		for i, c := range in.Cidades {
			key := fmt.Sprintf("c%d", i)
			placeholders[i] = "@" + key
			params[key] = c
		}
		inList := strings.Join(placeholders, ", ")

		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}

		var diasBQ []relDiaBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT city_name, date, temp_max_c, temp_min_c, precipitation_mm, wind_speed_max_kmh
			FROM %s
			WHERE city_name IN (%s)
			  AND date BETWEEN @inicio AND @fim
			ORDER BY city_name, date
		`, tbl, inList), params, &diasBQ); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando dias do relatório", err)
		}

		var subsBQ []relSubBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT city_name, %s
			FROM %s
			WHERE city_name IN (%s)
			  AND date BETWEEN @inicio AND @fim
			GROUP BY city_name
			ORDER BY city_name
		`, relCidadeAggSQL, tbl, inList), params, &subsBQ); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando subtotais", err)
		}

		var totalBQ []relTotalBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT %s
			FROM %s
			WHERE city_name IN (%s)
			  AND date BETWEEN @inicio AND @fim
		`, relCidadeAggSQL, tbl, inList), params, &totalBQ); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando total geral", err)
		}

		dias := make([]RelatorioDiaRow, 0, len(diasBQ))
		for _, r := range diasBQ {
			dias = append(dias, RelatorioDiaRow{
				Date:            r.Date.Date.String(),
				CityName:        r.CityName,
				TempMaxC:        bq.NullFloatPtr(r.TempMaxC),
				TempMinC:        bq.NullFloatPtr(r.TempMinC),
				PrecipitationMM: bq.NullFloatPtr(r.PrecipitationMM),
				WindSpeedMaxKmh: bq.NullFloatPtr(r.WindSpeedMaxKmh),
			})
		}

		subs := make([]RelatorioSubtotalRow, 0, len(subsBQ))
		for _, r := range subsBQ {
			subs = append(subs, RelatorioSubtotalRow{
				CityName:        r.CityName,
				TempMaxima:      bq.NullFloatPtr(r.TempMaxima),
				TempMaximaMedia: bq.NullFloatPtr(r.TempMaximaMedia),
				TempMinima:      bq.NullFloatPtr(r.TempMinima),
				TempMinimaMedia: bq.NullFloatPtr(r.TempMinimaMedia),
				PrecipAcumulada: bq.NullFloatPtr(r.PrecipAcumulada),
				VentoMaximo:     bq.NullFloatPtr(r.VentoMaximo),
			})
		}

		var totalGeral *RelatorioSubtotalRow
		if len(totalBQ) > 0 && totalBQ[0].TempMaxima.Valid {
			t := totalBQ[0]
			totalGeral = &RelatorioSubtotalRow{
				CityName:        "Total Geral",
				TempMaxima:      bq.NullFloatPtr(t.TempMaxima),
				TempMaximaMedia: bq.NullFloatPtr(t.TempMaximaMedia),
				TempMinima:      bq.NullFloatPtr(t.TempMinima),
				TempMinimaMedia: bq.NullFloatPtr(t.TempMinimaMedia),
				PrecipAcumulada: bq.NullFloatPtr(t.PrecipAcumulada),
				VentoMaximo:     bq.NullFloatPtr(t.VentoMaximo),
			}
		}

		return &struct{ Body RelatorioCidadeResponse }{
			Body: RelatorioCidadeResponse{Dias: dias, Subtotais: subs, TotalGeral: totalGeral},
		}, nil
	})
}
