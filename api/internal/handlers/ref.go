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

type DateMetaResponse struct {
	MinDate *string `json:"min_date"`
	MaxDate *string `json:"max_date"`
}

type PipelineHealthResponse struct {
	LastDate            *string    `json:"last_date"`
	LastExtractedAt     *time.Time `json:"last_extracted_at"`
	CitiesOnLastDate    int64      `json:"cities_on_last_date"`
	TotalExpectedCities int        `json:"total_expected_cities"`
	TotalDailyRows      int64      `json:"total_daily_rows"`
}

type mesoRow struct {
	Mesoregion string `bigquery:"mesoregion"`
}

type cityNameRow struct {
	CityName string `bigquery:"city_name"`
}

type pipelineHealthBQRow struct {
	LastExtractedAt  bigquery.NullTimestamp `bigquery:"last_extracted_at"`
	TotalDailyRows   bigquery.NullInt64     `bigquery:"total_daily_rows"`
	CitiesOnLastDate bigquery.NullInt64     `bigquery:"cities_on_last_date"`
}

func (s *Service) getMesorregioesList(ctx context.Context) ([]string, error) {
	s.refMu.RLock()
	if s.mesorregioes != nil {
		out := append([]string(nil), s.mesorregioes...)
		s.refMu.RUnlock()
		return out, nil
	}
	s.refMu.RUnlock()

	tbl, err := s.bq.Tbl(tableLocs, true)
	if err != nil {
		return nil, err
	}
	var rows []mesoRow
	sql := fmt.Sprintf(`
		SELECT DISTINCT mesoregion
		FROM %s
		WHERE mesoregion IS NOT NULL
		ORDER BY mesoregion
	`, tbl)
	if err := s.bq.QueryInto(ctx, sql, nil, &rows); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Mesoregion)
	}
	s.refMu.Lock()
	s.mesorregioes = out
	s.refMu.Unlock()
	return append([]string(nil), out...), nil
}

func (s *Service) getCidadesList(ctx context.Context) ([]string, error) {
	s.refMu.RLock()
	if s.cidades != nil {
		out := append([]string(nil), s.cidades...)
		s.refMu.RUnlock()
		return out, nil
	}
	s.refMu.RUnlock()

	tbl, err := s.bq.Tbl(tableLocs, true)
	if err != nil {
		return nil, err
	}
	var rows []cityNameRow
	sql := fmt.Sprintf(`
		SELECT city_name
		FROM %s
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
	s.cidades = out
	s.refMu.Unlock()
	return append([]string(nil), out...), nil
}

func (s *Service) registerRef(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "ref-mesorregioes",
		Method:      http.MethodGet,
		Path:        "/api/v1/ref/mesorregioes",
		Summary:     "Lista de mesorregiões",
		Tags:        []string{"ref"},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []string }, error) {
		list, err := s.getMesorregioesList(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro consultando mesorregiões", err)
		}
		return &struct{ Body []string }{Body: list}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "ref-cidades",
		Method:      http.MethodGet,
		Path:        "/api/v1/ref/cidades",
		Summary:     "Lista de municípios",
		Tags:        []string{"ref"},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []string }, error) {
		list, err := s.getCidadesList(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro consultando cidades", err)
		}
		return &struct{ Body []string }{Body: list}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "ref-daily-meta",
		Method:      http.MethodGet,
		Path:        "/api/v1/ref/daily-meta",
		Summary:     "Limites de data de mart_climate__daily_facts",
		Tags:        []string{"ref"},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body DateMetaResponse }, error) {
		minD, err := s.bq.MinDate(ctx, tableDaily)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro consultando min_date", err)
		}
		maxD, err := s.bq.MaxDate(ctx, tableDaily)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro consultando max_date", err)
		}
		return &struct{ Body DateMetaResponse }{Body: DateMetaResponse{MinDate: minD, MaxDate: maxD}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "ref-alerts-meta",
		Method:      http.MethodGet,
		Path:        "/api/v1/ref/alerts-meta",
		Summary:     "Limites de data de mart_climate__alerts",
		Tags:        []string{"ref"},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body DateMetaResponse }, error) {
		minD, err := s.bq.MinDate(ctx, tableAlerts)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro consultando min_date", err)
		}
		maxD, err := s.bq.MaxDate(ctx, tableAlerts)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro consultando max_date", err)
		}
		return &struct{ Body DateMetaResponse }{Body: DateMetaResponse{MinDate: minD, MaxDate: maxD}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "ref-pipeline-health",
		Method:      http.MethodGet,
		Path:        "/api/v1/ref/pipeline-health",
		Summary:     "Observabilidade e frescor da camada marts",
		Tags:        []string{"ref"},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body PipelineHealthResponse }, error) {
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableDaily)
		if err != nil {
			return nil, err
		}
		cidades, err := s.getCidadesList(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro consultando cidades", err)
		}
		if anchorStr == nil {
			return &struct{ Body PipelineHealthResponse }{
				Body: PipelineHealthResponse{TotalExpectedCities: len(cidades)},
			}, nil
		}
		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []pipelineHealthBQRow
		sql := fmt.Sprintf(`
			SELECT
			  MAX(_extracted_at) AS last_extracted_at,
			  COUNT(*) AS total_daily_rows,
			  COUNT(DISTINCT IF(date = @max_date, location_id, NULL)) AS cities_on_last_date
			FROM %s
		`, tbl)
		if err := s.bq.QueryInto(ctx, sql, map[string]any{"max_date": anchorDate}, &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando pipeline-health", err)
		}
		resp := PipelineHealthResponse{
			LastDate:            anchorStr,
			TotalExpectedCities: len(cidades),
		}
		if len(rows) > 0 {
			resp.LastExtractedAt = bq.NullTimePtr(rows[0].LastExtractedAt)
			if rows[0].CitiesOnLastDate.Valid {
				resp.CitiesOnLastDate = rows[0].CitiesOnLastDate.Int64
			}
			if rows[0].TotalDailyRows.Valid {
				resp.TotalDailyRows = rows[0].TotalDailyRows.Int64
			}
		}
		return &struct{ Body PipelineHealthResponse }{Body: resp}, nil
	})
}
