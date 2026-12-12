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

// relCidadeGroupingBQRow representa uma linha do resultado unificado com GROUPING SETS (spec 031):
//   - g_cidade == 0 && g_dia == 0 -> linha diária (colunas dia_* sem arredondamento)
//   - g_cidade == 0 && g_dia == 1 -> subtotal por cidade (colunas arredondadas 1 casa)
//   - g_cidade == 1 && g_dia == 1 -> total geral (colunas arredondadas 1 casa)
type relCidadeGroupingBQRow struct {
	GCidade         int64                `bigquery:"g_cidade"`
	GDia            int64                `bigquery:"g_dia"`
	CityName        bigquery.NullString  `bigquery:"city_name"`
	Date            bigquery.NullDate    `bigquery:"date"`
	DiaTempMax      bigquery.NullFloat64 `bigquery:"dia_temp_max"`
	DiaTempMin      bigquery.NullFloat64 `bigquery:"dia_temp_min"`
	DiaPrecip       bigquery.NullFloat64 `bigquery:"dia_precip"`
	DiaVento        bigquery.NullFloat64 `bigquery:"dia_vento"`
	TempMaxima      bigquery.NullFloat64 `bigquery:"temp_maxima"`
	TempMaximaMedia bigquery.NullFloat64 `bigquery:"temp_maxima_media"`
	TempMinima      bigquery.NullFloat64 `bigquery:"temp_minima"`
	TempMinimaMedia bigquery.NullFloat64 `bigquery:"temp_minima_media"`
	PrecipAcumulada bigquery.NullFloat64 `bigquery:"precip_acumulada"`
	VentoMaximo     bigquery.NullFloat64 `bigquery:"vento_maximo"`
}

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

		// Consulta única com GROUPING SETS devolvendo dias, subtotais e total geral (spec 031).
		var rows []relCidadeGroupingBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT
			  GROUPING(city_name)               AS g_cidade,
			  GROUPING(date)                    AS g_dia,
			  city_name,
			  date,
			  MAX(temp_max_c)                   AS dia_temp_max,
			  MIN(temp_min_c)                   AS dia_temp_min,
			  SUM(precipitation_mm)             AS dia_precip,
			  MAX(wind_speed_max_kmh)           AS dia_vento,
			  ROUND(MAX(temp_max_c), 1)         AS temp_maxima,
			  ROUND(AVG(temp_max_c), 1)         AS temp_maxima_media,
			  ROUND(MIN(temp_min_c), 1)         AS temp_minima,
			  ROUND(AVG(temp_min_c), 1)         AS temp_minima_media,
			  ROUND(SUM(precipitation_mm), 1)   AS precip_acumulada,
			  ROUND(MAX(wind_speed_max_kmh), 1) AS vento_maximo
			FROM %s
			WHERE city_name IN (%s)
			  AND date BETWEEN @inicio AND @fim
			GROUP BY GROUPING SETS ((city_name, date), (city_name), ())
			ORDER BY g_cidade, city_name, g_dia, date
		`, tbl, inList), params, &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando relatório por cidade", err)
		}

		dias := make([]RelatorioDiaRow, 0)
		subs := make([]RelatorioSubtotalRow, 0)
		var totalGeral *RelatorioSubtotalRow

		for _, r := range rows {
			switch {
			case r.GCidade == 0 && r.GDia == 0:
				dias = append(dias, RelatorioDiaRow{
					Date:            r.Date.Date.String(),
					CityName:        r.CityName.StringVal,
					TempMaxC:        bq.NullFloatPtr(r.DiaTempMax),
					TempMinC:        bq.NullFloatPtr(r.DiaTempMin),
					PrecipitationMM: bq.NullFloatPtr(r.DiaPrecip),
					WindSpeedMaxKmh: bq.NullFloatPtr(r.DiaVento),
				})
			case r.GCidade == 0 && r.GDia == 1:
				subs = append(subs, RelatorioSubtotalRow{
					CityName:        r.CityName.StringVal,
					TempMaxima:      bq.NullFloatPtr(r.TempMaxima),
					TempMaximaMedia: bq.NullFloatPtr(r.TempMaximaMedia),
					TempMinima:      bq.NullFloatPtr(r.TempMinima),
					TempMinimaMedia: bq.NullFloatPtr(r.TempMinimaMedia),
					PrecipAcumulada: bq.NullFloatPtr(r.PrecipAcumulada),
					VentoMaximo:     bq.NullFloatPtr(r.VentoMaximo),
				})
			case r.GCidade == 1 && r.GDia == 1:
				if r.TempMaxima.Valid {
					totalGeral = &RelatorioSubtotalRow{
						CityName:        "Total Geral",
						TempMaxima:      bq.NullFloatPtr(r.TempMaxima),
						TempMaximaMedia: bq.NullFloatPtr(r.TempMaximaMedia),
						TempMinima:      bq.NullFloatPtr(r.TempMinima),
						TempMinimaMedia: bq.NullFloatPtr(r.TempMinimaMedia),
						PrecipAcumulada: bq.NullFloatPtr(r.PrecipAcumulada),
						VentoMaximo:     bq.NullFloatPtr(r.VentoMaximo),
					}
				}
			}
		}

		return &struct{ Body RelatorioCidadeResponse }{
			Body: RelatorioCidadeResponse{Dias: dias, Subtotais: subs, TotalGeral: totalGeral},
		}, nil
	})
}
