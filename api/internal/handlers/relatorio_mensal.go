package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel-dev/weather-analytics/api/internal/bq"
)

type MesRow struct {
	YearMonth       string   `json:"year_month"`
	CityName        string   `json:"city_name"`
	TempMaxMedia    *float64 `json:"temp_max_media"`
	TempMinMedia    *float64 `json:"temp_min_media"`
	AmplitudeMedia  *float64 `json:"amplitude_media"`
	PrecipAcumulada *float64 `json:"precip_acumulada"`
	DiasChuva       int64    `json:"dias_chuva"`
	VentoMaximo     *float64 `json:"vento_maximo"`
}

type MensalAgg struct {
	CityName        string   `json:"city_name"`
	TempMaxMedia    *float64 `json:"temp_max_media"`
	TempMinMedia    *float64 `json:"temp_min_media"`
	AmplitudeMedia  *float64 `json:"amplitude_media"`
	PrecipAcumulada *float64 `json:"precip_acumulada"`
	DiasChuva       int64    `json:"dias_chuva"`
	VentoMaximo     *float64 `json:"vento_maximo"`
}

type RelatorioMensalResponse struct {
	Meses      []MesRow    `json:"meses"`
	Subtotais  []MensalAgg `json:"subtotais"`
	TotalGeral *MensalAgg  `json:"total_geral"`
}

type relatorioMensalInput struct {
	Cidades []string `query:"cidades" required:"true"`
	Inicio  string   `query:"inicio" required:"true"`
	Fim     string   `query:"fim" required:"true"`
}

func (in *relatorioMensalInput) Resolve(ctx huma.Context) []error {
	if repeated := extractRepeatedQuery(ctx.URL(), "cidades"); len(repeated) > 0 {
		in.Cidades = repeated
	}
	return nil
}

type mesBQRow struct {
	YearMonth       string               `bigquery:"year_month"`
	CityName        string               `bigquery:"city_name"`
	TempMaxMedia    bigquery.NullFloat64 `bigquery:"temp_max_media"`
	TempMinMedia    bigquery.NullFloat64 `bigquery:"temp_min_media"`
	AmplitudeMedia  bigquery.NullFloat64 `bigquery:"amplitude_media"`
	PrecipAcumulada bigquery.NullFloat64 `bigquery:"precip_acumulada"`
	DiasChuva       int64                `bigquery:"dias_chuva"`
	VentoMaximo     bigquery.NullFloat64 `bigquery:"vento_maximo"`
}

type mensalSubBQRow struct {
	CityName        string               `bigquery:"city_name"`
	TempMaxMedia    bigquery.NullFloat64 `bigquery:"temp_max_media"`
	TempMinMedia    bigquery.NullFloat64 `bigquery:"temp_min_media"`
	AmplitudeMedia  bigquery.NullFloat64 `bigquery:"amplitude_media"`
	PrecipAcumulada bigquery.NullFloat64 `bigquery:"precip_acumulada"`
	DiasChuva       int64                `bigquery:"dias_chuva"`
	VentoMaximo     bigquery.NullFloat64 `bigquery:"vento_maximo"`
}

type mensalTotalBQRow struct {
	TempMaxMedia    bigquery.NullFloat64 `bigquery:"temp_max_media"`
	TempMinMedia    bigquery.NullFloat64 `bigquery:"temp_min_media"`
	AmplitudeMedia  bigquery.NullFloat64 `bigquery:"amplitude_media"`
	PrecipAcumulada bigquery.NullFloat64 `bigquery:"precip_acumulada"`
	DiasChuva       int64                `bigquery:"dias_chuva"`
	VentoMaximo     bigquery.NullFloat64 `bigquery:"vento_maximo"`
}

// parseYearMonth valida estritamente YYYY-MM (ano 0001..9999, mês 01..12) e
// devolve o 1º dia do mês (para filtro na coluna de partição `date` — spec 033).
func parseYearMonth(s string) (civil.Date, error) {
	if len(s) != 7 || s[4] != '-' {
		return civil.Date{}, fmt.Errorf("formato inválido: %q", s)
	}
	year, err := strconv.Atoi(s[:4])
	if err != nil || year < 1 || year > 9999 {
		return civil.Date{}, fmt.Errorf("ano inválido: %q", s)
	}
	month, err := strconv.Atoi(s[5:])
	if err != nil || month < 1 || month > 12 {
		return civil.Date{}, fmt.Errorf("mês inválido: %q", s)
	}
	return civil.Date{Year: year, Month: time.Month(month), Day: 1}, nil
}

// nextMonthFirstDay devolve o 1º dia do mês seguinte para limite superior exclusivo (`date < @fim_date_excl`).
func nextMonthFirstDay(d civil.Date) (civil.Date, error) {
	if d.Month == time.December {
		if d.Year >= 9999 {
			return civil.Date{}, fmt.Errorf("mês final fora do intervalo representável: %s", d.String())
		}
		return civil.Date{Year: d.Year + 1, Month: time.January, Day: 1}, nil
	}
	return civil.Date{Year: d.Year, Month: d.Month + 1, Day: 1}, nil
}

const relMensalAggSQL = `
	ROUND(AVG(temp_max_c), 1)                        AS temp_max_media,
	ROUND(AVG(temp_min_c), 1)                        AS temp_min_media,
	ROUND(AVG(temp_amplitude_c), 1)                  AS amplitude_media,
	ROUND(SUM(precipitation_mm), 1)                  AS precip_acumulada,
	COUNTIF(precipitation_mm > 0)                    AS dias_chuva,
	ROUND(MAX(wind_speed_max_kmh), 1)                AS vento_maximo
`

func (s *Service) registerRelatorioMensal(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "relatorio-mensal-dados",
		Method:      http.MethodGet,
		Path:        "/api/v1/relatorio-mensal/dados",
		Summary:     "Consolidado mensal por cidade com subtotais e total geral",
		Tags:        []string{"relatorio-mensal"},
	}, func(ctx context.Context, in *relatorioMensalInput) (*struct{ Body RelatorioMensalResponse }, error) {
		if len(in.Cidades) == 0 {
			return nil, huma.Error422UnprocessableEntity("Informe ao menos uma cidade.")
		}
		inicioDate, err := parseYearMonth(in.Inicio)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity("`inicio`/`fim` devem ser YYYY-MM válidos.")
		}
		fimMonthStart, err := parseYearMonth(in.Fim)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity("`inicio`/`fim` devem ser YYYY-MM válidos.")
		}
		fimDateExcl, err := nextMonthFirstDay(fimMonthStart)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity("`fim` fora do intervalo representável.")
		}
		if inicioDate.After(fimMonthStart) {
			return nil, huma.Error422UnprocessableEntity("`inicio` posterior a `fim`.")
		}
		for _, city := range in.Cidades {
			if err := s.requireCidade(ctx, city); err != nil {
				return nil, err
			}
		}

		placeholders := make([]string, len(in.Cidades))
		params := map[string]any{
			"inicio":        in.Inicio,
			"fim":           in.Fim,
			"inicio_date":   inicioDate,
			"fim_date_excl": fimDateExcl,
		}
		for i, c := range in.Cidades {
			key := fmt.Sprintf("c%d", i)
			placeholders[i] = "@" + key
			params[key] = c
		}
		// Filtro em `date` poda partições mensais no BigQuery (spec 033);
		// `year_month` é mantido por redundância e aproveitamento do cluster.
		where := fmt.Sprintf(
			"WHERE city_name IN (%s)\n  AND date >= @inicio_date\n  AND date < @fim_date_excl\n  AND year_month BETWEEN @inicio AND @fim",
			strings.Join(placeholders, ", "),
		)

		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}

		var mesesBQ []mesBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT year_month, city_name, %s
			FROM %s
			%s
			GROUP BY year_month, city_name
			ORDER BY city_name, year_month
		`, relMensalAggSQL, tbl, where), params, &mesesBQ); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando consolidado mensal", err)
		}

		var subsBQ []mensalSubBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT city_name, %s
			FROM %s
			%s
			GROUP BY city_name
			ORDER BY city_name
		`, relMensalAggSQL, tbl, where), params, &subsBQ); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando subtotais mensais", err)
		}

		var totalBQ []mensalTotalBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT %s
			FROM %s
			%s
		`, relMensalAggSQL, tbl, where), params, &totalBQ); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando total geral mensal", err)
		}

		meses := make([]MesRow, 0, len(mesesBQ))
		for _, r := range mesesBQ {
			meses = append(meses, MesRow{
				YearMonth:       r.YearMonth,
				CityName:        r.CityName,
				TempMaxMedia:    bq.NullFloatPtr(r.TempMaxMedia),
				TempMinMedia:    bq.NullFloatPtr(r.TempMinMedia),
				AmplitudeMedia:  bq.NullFloatPtr(r.AmplitudeMedia),
				PrecipAcumulada: bq.NullFloatPtr(r.PrecipAcumulada),
				DiasChuva:       r.DiasChuva,
				VentoMaximo:     bq.NullFloatPtr(r.VentoMaximo),
			})
		}

		subs := make([]MensalAgg, 0, len(subsBQ))
		for _, r := range subsBQ {
			subs = append(subs, MensalAgg{
				CityName:        r.CityName,
				TempMaxMedia:    bq.NullFloatPtr(r.TempMaxMedia),
				TempMinMedia:    bq.NullFloatPtr(r.TempMinMedia),
				AmplitudeMedia:  bq.NullFloatPtr(r.AmplitudeMedia),
				PrecipAcumulada: bq.NullFloatPtr(r.PrecipAcumulada),
				DiasChuva:       r.DiasChuva,
				VentoMaximo:     bq.NullFloatPtr(r.VentoMaximo),
			})
		}

		var totalGeral *MensalAgg
		if len(totalBQ) > 0 && totalBQ[0].TempMaxMedia.Valid {
			t := totalBQ[0]
			totalGeral = &MensalAgg{
				CityName:        "Total Geral",
				TempMaxMedia:    bq.NullFloatPtr(t.TempMaxMedia),
				TempMinMedia:    bq.NullFloatPtr(t.TempMinMedia),
				AmplitudeMedia:  bq.NullFloatPtr(t.AmplitudeMedia),
				PrecipAcumulada: bq.NullFloatPtr(t.PrecipAcumulada),
				DiasChuva:       t.DiasChuva,
				VentoMaximo:     bq.NullFloatPtr(t.VentoMaximo),
			}
		}

		return &struct{ Body RelatorioMensalResponse }{
			Body: RelatorioMensalResponse{Meses: meses, Subtotais: subs, TotalGeral: totalGeral},
		}, nil
	})
}
