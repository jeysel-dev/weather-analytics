package handlers

import (
	"context"
	"fmt"
	"net/http"

	"cloud.google.com/go/bigquery"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel-dev/weather-analytics/api/internal/bq"
)

type PrecipRankingItem struct {
	CityName   string   `json:"city_name"`
	Mesoregion *string  `json:"mesoregion"`
	TotalMM    *float64 `json:"total_mm"`
	DiasChuva  int64    `json:"dias_chuva"`
}

type PrecipRankingResponse struct {
	Rows []PrecipRankingItem `json:"rows"`
}

type IntensidadeRow struct {
	PrecipitationClass *string `json:"precipitation_class"`
	Qtd                int64   `json:"qtd"`
}

type IntensidadeResponse struct {
	Rows []IntensidadeRow `json:"rows"`
}

type PrecipHeatmapRow struct {
	Date       string   `json:"date"`
	Mesoregion *string  `json:"mesoregion"`
	AvgPrecip  *float64 `json:"avg_precip"`
}

type PrecipHeatmapResponse struct {
	Rows []PrecipHeatmapRow `json:"rows"`
}

type precipRankingBQRow struct {
	CityName   string               `bigquery:"city_name"`
	Mesoregion bigquery.NullString  `bigquery:"mesoregion"`
	TotalMM    bigquery.NullFloat64 `bigquery:"total_mm"`
	DiasChuva  int64                `bigquery:"dias_chuva"`
}

type intensidadeBQRow struct {
	PrecipitationClass bigquery.NullString `bigquery:"precipitation_class"`
	Qtd                int64               `bigquery:"qtd"`
}

type precipHeatmapBQRow struct {
	Date       bigquery.NullDate    `bigquery:"date"`
	Mesoregion bigquery.NullString  `bigquery:"mesoregion"`
	AvgPrecip  bigquery.NullFloat64 `bigquery:"avg_precip"`
}

func (s *Service) registerPrecipitacao(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "precipitacao-ranking",
		Method:      http.MethodGet,
		Path:        "/api/v1/precipitacao/ranking",
		Summary:     "Ranking de precipitação acumulada por município",
		Tags:        []string{"precipitacao"},
	}, func(ctx context.Context, in *mesoDaysInput) (*struct{ Body PrecipRankingResponse }, error) {
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableDaily)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body PrecipRankingResponse }{Body: PrecipRankingResponse{Rows: []PrecipRankingItem{}}}, nil
		}
		clause, mesoParams, err := s.mesoFilter(ctx, in.Meso)
		if err != nil {
			return nil, err
		}
		limit := int64(20)
		if len(mesoParams) > 0 {
			limit = 300
		}
		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []precipRankingBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT city_name, mesoregion,
			       ROUND(SUM(precipitation_mm), 1)                  AS total_mm,
			       COUNT(CASE WHEN precipitation_mm > 0 THEN 1 END) AS dias_chuva
			FROM %s
			WHERE date >= DATE_SUB(@max_date, INTERVAL @days DAY)
			  %s
			GROUP BY city_name, mesoregion
			ORDER BY total_mm DESC
			LIMIT @limit
		`, tbl, clause), mergeParams(map[string]any{"max_date": anchorDate, "days": int64(in.Days), "limit": limit}, mesoParams), &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando ranking precipitação", err)
		}
		out := make([]PrecipRankingItem, 0, len(rows))
		for _, r := range rows {
			out = append(out, PrecipRankingItem{
				CityName:   r.CityName,
				Mesoregion: bq.NullStrPtr(r.Mesoregion),
				TotalMM:    bq.NullFloatPtr(r.TotalMM),
				DiasChuva:  r.DiasChuva,
			})
		}
		return &struct{ Body PrecipRankingResponse }{Body: PrecipRankingResponse{Rows: out}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "precipitacao-intensidade",
		Method:      http.MethodGet,
		Path:        "/api/v1/precipitacao/intensidade",
		Summary:     "Distribuição por classe de intensidade de precipitação",
		Tags:        []string{"precipitacao"},
	}, func(ctx context.Context, in *mesoDaysInput) (*struct{ Body IntensidadeResponse }, error) {
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableDaily)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body IntensidadeResponse }{Body: IntensidadeResponse{Rows: []IntensidadeRow{}}}, nil
		}
		clause, mesoParams, err := s.mesoFilter(ctx, in.Meso)
		if err != nil {
			return nil, err
		}
		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []intensidadeBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT precipitation_class, COUNT(*) AS qtd
			FROM %s
			WHERE date >= DATE_SUB(@max_date, INTERVAL @days DAY)
			  %s
			GROUP BY precipitation_class
			ORDER BY qtd DESC
		`, tbl, clause), mergeParams(map[string]any{"max_date": anchorDate, "days": int64(in.Days)}, mesoParams), &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando intensidade", err)
		}
		out := make([]IntensidadeRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, IntensidadeRow{
				PrecipitationClass: bq.NullStrPtr(r.PrecipitationClass),
				Qtd:                r.Qtd,
			})
		}
		return &struct{ Body IntensidadeResponse }{Body: IntensidadeResponse{Rows: out}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "precipitacao-heatmap-mesorregiao",
		Method:      http.MethodGet,
		Path:        "/api/v1/precipitacao/heatmap-mesorregiao",
		Summary:     "Precipitação média diária por mesorregião",
		Tags:        []string{"precipitacao"},
	}, func(ctx context.Context, in *daysOnly90Input) (*struct{ Body PrecipHeatmapResponse }, error) {
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableDaily)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body PrecipHeatmapResponse }{Body: PrecipHeatmapResponse{Rows: []PrecipHeatmapRow{}}}, nil
		}
		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []precipHeatmapBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT date, mesoregion, ROUND(AVG(precipitation_mm), 1) AS avg_precip
			FROM %s
			WHERE date >= DATE_SUB(@max_date, INTERVAL @days DAY)
			GROUP BY date, mesoregion
			ORDER BY date
		`, tbl), map[string]any{"max_date": anchorDate, "days": int64(in.Days)}, &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando heatmap precipitação", err)
		}
		out := make([]PrecipHeatmapRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, PrecipHeatmapRow{
				Date:       r.Date.Date.String(),
				Mesoregion: bq.NullStrPtr(r.Mesoregion),
				AvgPrecip:  bq.NullFloatPtr(r.AvgPrecip),
			})
		}
		return &struct{ Body PrecipHeatmapResponse }{Body: PrecipHeatmapResponse{Rows: out}}, nil
	})
}
