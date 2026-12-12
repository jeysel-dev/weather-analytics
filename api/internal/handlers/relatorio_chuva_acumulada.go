package handlers

import (
	"context"
	"fmt"
	"net/http"

	"cloud.google.com/go/bigquery"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel-dev/weather-analytics/api/internal/bq"
)

type ChuvaAcumuladaRow struct {
	CityName        string   `json:"city_name"`
	Mesoregion      *string  `json:"mesoregion"`
	PrecipAcumulada *float64 `json:"precip_acumulada"`
	DiasChuva       int64    `json:"dias_chuva"`
	MaiorDiaMM      *float64 `json:"maior_dia_mm"`
	MaiorDiaData    *string  `json:"maior_dia_data"`
}

type RelatorioChuvaAcumuladaResponse struct {
	Rows []ChuvaAcumuladaRow `json:"rows"`
}

type relatorioChuvaInput struct {
	Dias   int    `query:"dias" default:"30" minimum:"7" maximum:"365"`
	Meso   string `query:"meso"`
	Cidade string `query:"cidade"`
}

type chuvaAcumuladaBQRow struct {
	CityName        string               `bigquery:"city_name"`
	Mesoregion      bigquery.NullString  `bigquery:"mesoregion"`
	PrecipAcumulada bigquery.NullFloat64 `bigquery:"precip_acumulada"`
	DiasChuva       int64                `bigquery:"dias_chuva"`
	MaiorDiaMM      bigquery.NullFloat64 `bigquery:"maior_dia_mm"`
	MaiorDiaData    bigquery.NullDate    `bigquery:"maior_dia_data"`
}

func (s *Service) registerRelatorioChuvaAcumulada(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "relatorio-chuva-acumulada-dados",
		Method:      http.MethodGet,
		Path:        "/api/v1/relatorio-chuva-acumulada/dados",
		Summary:     "Ranking tabular de chuva acumulada por município",
		Tags:        []string{"relatorio-chuva-acumulada"},
	}, func(ctx context.Context, in *relatorioChuvaInput) (*struct{ Body RelatorioChuvaAcumuladaResponse }, error) {
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableDaily)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body RelatorioChuvaAcumuladaResponse }{
				Body: RelatorioChuvaAcumuladaResponse{Rows: []ChuvaAcumuladaRow{}},
			}, nil
		}
		mesoClause, mesoParams, err := s.mesoFilter(ctx, in.Meso)
		if err != nil {
			return nil, err
		}
		cidadeClause, cidadeParams, err := s.cidadeFilter(ctx, in.Cidade)
		if err != nil {
			return nil, err
		}
		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []chuvaAcumuladaBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT
			  city_name,
			  mesoregion,
			  ROUND(SUM(precipitation_mm), 1) AS precip_acumulada,
			  COUNTIF(precipitation_mm > 0)   AS dias_chuva,
			  ROUND(MAX(precipitation_mm), 1) AS maior_dia_mm,
			  MAX_BY(date, precipitation_mm)  AS maior_dia_data
			FROM %s
			WHERE date >= DATE_SUB(@max_date, INTERVAL @dias DAY)
			  %s
			  %s
			GROUP BY city_name, mesoregion
			ORDER BY precip_acumulada DESC, city_name
		`, tbl, mesoClause, cidadeClause), mergeParams(map[string]any{"max_date": anchorDate, "dias": int64(in.Dias)}, mesoParams, cidadeParams), &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando chuva acumulada", err)
		}
		out := make([]ChuvaAcumuladaRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, ChuvaAcumuladaRow{
				CityName:        r.CityName,
				Mesoregion:      bq.NullStrPtr(r.Mesoregion),
				PrecipAcumulada: bq.NullFloatPtr(r.PrecipAcumulada),
				DiasChuva:       r.DiasChuva,
				MaiorDiaMM:      bq.NullFloatPtr(r.MaiorDiaMM),
				MaiorDiaData:    bq.NullDatePtr(r.MaiorDiaData),
			})
		}
		return &struct{ Body RelatorioChuvaAcumuladaResponse }{Body: RelatorioChuvaAcumuladaResponse{Rows: out}}, nil
	})
}
