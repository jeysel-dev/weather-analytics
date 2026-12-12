package handlers

import (
	"context"
	"fmt"
	"net/http"

	"cloud.google.com/go/bigquery"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel-dev/weather-analytics/api/internal/bq"
)

type TempRankingItem struct {
	CityName   string   `json:"city_name"`
	Mesoregion *string  `json:"mesoregion"`
	Media      *float64 `json:"media"`
}

type TempRankingsResponse struct {
	Quentes []TempRankingItem `json:"quentes"`
	Frios   []TempRankingItem `json:"frios"`
}

type TendenciaRow struct {
	Date       string   `json:"date"`
	Mesoregion *string  `json:"mesoregion"`
	TempAvg    *float64 `json:"temp_avg"`
}

type TendenciaResponse struct {
	Rows []TendenciaRow `json:"rows"`
}

type AnomaliaRow struct {
	Date       string   `json:"date"`
	Mesoregion *string  `json:"mesoregion"`
	Anomaly    *float64 `json:"anomaly"`
}

type AnomaliaResponse struct {
	Rows []AnomaliaRow `json:"rows"`
}

type MapaRow struct {
	CityName    string   `json:"city_name"`
	Mesoregion  *string  `json:"mesoregion"`
	AltitudeM   *float64 `json:"altitude_m"`
	TempAvg     *float64 `json:"temp_avg"`
	TempMax     *float64 `json:"temp_max"`
	TempMin     *float64 `json:"temp_min"`
	PrecipTotal *float64 `json:"precip_total"`
}

type MapaResponse struct {
	Rows []MapaRow `json:"rows"`
}

type SazonalRow struct {
	Estacao        string   `json:"estacao"`
	TempMaxMedia   *float64 `json:"temp_max_media"`
	TempMedia      *float64 `json:"temp_media"`
	TempMinMedia   *float64 `json:"temp_min_media"`
	AmplitudeMedia *float64 `json:"amplitude_media"`
	PrecipMediaDia *float64 `json:"precip_media_dia"`
}

type SazonalResponse struct {
	Rows []SazonalRow `json:"rows"`
}

type tempRankingBQRow struct {
	CityName   string               `bigquery:"city_name"`
	Mesoregion bigquery.NullString  `bigquery:"mesoregion"`
	Media      bigquery.NullFloat64 `bigquery:"media"`
}

type tendenciaBQRow struct {
	Date       bigquery.NullDate    `bigquery:"date"`
	Mesoregion bigquery.NullString  `bigquery:"mesoregion"`
	TempAvg    bigquery.NullFloat64 `bigquery:"temp_avg"`
}

type anomaliaBQRow struct {
	Date       bigquery.NullDate    `bigquery:"date"`
	Mesoregion bigquery.NullString  `bigquery:"mesoregion"`
	Anomaly    bigquery.NullFloat64 `bigquery:"anomaly"`
}

type mapaBQRow struct {
	CityName    string               `bigquery:"city_name"`
	Mesoregion  bigquery.NullString  `bigquery:"mesoregion"`
	AltitudeM   bigquery.NullFloat64 `bigquery:"altitude_m"`
	TempAvg     bigquery.NullFloat64 `bigquery:"temp_avg"`
	TempMax     bigquery.NullFloat64 `bigquery:"temp_max"`
	TempMin     bigquery.NullFloat64 `bigquery:"temp_min"`
	PrecipTotal bigquery.NullFloat64 `bigquery:"precip_total"`
}

type sazonalBQRow struct {
	Estacao        string               `bigquery:"estacao"`
	TempMaxMedia   bigquery.NullFloat64 `bigquery:"temp_max_media"`
	TempMedia      bigquery.NullFloat64 `bigquery:"temp_media"`
	TempMinMedia   bigquery.NullFloat64 `bigquery:"temp_min_media"`
	AmplitudeMedia bigquery.NullFloat64 `bigquery:"amplitude_media"`
	PrecipMediaDia bigquery.NullFloat64 `bigquery:"precip_media_dia"`
}

type mesoDaysInput struct {
	Meso string `query:"meso" doc:"Mesorregião (omitir ou 'Todas' = sem filtro)"`
	Days int    `query:"days" default:"7" minimum:"7" maximum:"90" doc:"Janela em dias (7–90, default 7)"`
}

type daysOnly90Input struct {
	Days int `query:"days" default:"7" minimum:"7" maximum:"90" doc:"Janela em dias (7–90, default 7)"`
}

func (s *Service) registerTemperatura(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "temperatura-rankings",
		Method:      http.MethodGet,
		Path:        "/api/v1/temperatura/rankings",
		Summary:     "Top 10 municípios mais quentes e mais frios",
		Tags:        []string{"temperatura"},
	}, func(ctx context.Context, in *mesoDaysInput) (*struct{ Body TempRankingsResponse }, error) {
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableDaily)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body TempRankingsResponse }{
				Body: TempRankingsResponse{Quentes: []TempRankingItem{}, Frios: []TempRankingItem{}},
			}, nil
		}
		clause, mesoParams, err := s.mesoFilter(ctx, in.Meso)
		if err != nil {
			return nil, err
		}
		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		params := mergeParams(map[string]any{"max_date": anchorDate, "days": int64(in.Days)}, mesoParams)

		var qRows []tempRankingBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT city_name, mesoregion, ROUND(AVG(temp_max_c), 1) AS media
			FROM %s
			WHERE date >= DATE_SUB(@max_date, INTERVAL @days DAY)
			  %s
			GROUP BY city_name, mesoregion
			ORDER BY media DESC
			LIMIT 10
		`, tbl, clause), params, &qRows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando ranking quentes", err)
		}

		var fRows []tempRankingBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT city_name, mesoregion, ROUND(AVG(temp_min_c), 1) AS media
			FROM %s
			WHERE date >= DATE_SUB(@max_date, INTERVAL @days DAY)
			  %s
			GROUP BY city_name, mesoregion
			ORDER BY media ASC
			LIMIT 10
		`, tbl, clause), params, &fRows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando ranking frios", err)
		}

		quentes := make([]TempRankingItem, 0, len(qRows))
		for _, r := range qRows {
			quentes = append(quentes, TempRankingItem{
				CityName:   r.CityName,
				Mesoregion: bq.NullStrPtr(r.Mesoregion),
				Media:      bq.NullFloatPtr(r.Media),
			})
		}
		frios := make([]TempRankingItem, 0, len(fRows))
		for _, r := range fRows {
			frios = append(frios, TempRankingItem{
				CityName:   r.CityName,
				Mesoregion: bq.NullStrPtr(r.Mesoregion),
				Media:      bq.NullFloatPtr(r.Media),
			})
		}
		return &struct{ Body TempRankingsResponse }{Body: TempRankingsResponse{Quentes: quentes, Frios: frios}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "temperatura-tendencia-mesorregiao",
		Method:      http.MethodGet,
		Path:        "/api/v1/temperatura/tendencia-mesorregiao",
		Summary:     "Tendência diária de temperatura média por mesorregião",
		Tags:        []string{"temperatura"},
	}, func(ctx context.Context, in *mesoDaysInput) (*struct{ Body TendenciaResponse }, error) {
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableDaily)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body TendenciaResponse }{Body: TendenciaResponse{Rows: []TendenciaRow{}}}, nil
		}
		clause, mesoParams, err := s.mesoFilter(ctx, in.Meso)
		if err != nil {
			return nil, err
		}
		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []tendenciaBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT date, mesoregion, ROUND(AVG(temp_avg_c), 1) AS temp_avg
			FROM %s
			WHERE date >= DATE_SUB(@max_date, INTERVAL @days DAY)
			  %s
			GROUP BY date, mesoregion
			ORDER BY date
		`, tbl, clause), mergeParams(map[string]any{"max_date": anchorDate, "days": int64(in.Days)}, mesoParams), &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando tendência", err)
		}
		out := make([]TendenciaRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, TendenciaRow{
				Date:       r.Date.Date.String(),
				Mesoregion: bq.NullStrPtr(r.Mesoregion),
				TempAvg:    bq.NullFloatPtr(r.TempAvg),
			})
		}
		return &struct{ Body TendenciaResponse }{Body: TendenciaResponse{Rows: out}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "temperatura-anomalia",
		Method:      http.MethodGet,
		Path:        "/api/v1/temperatura/anomalia",
		Summary:     "Heatmap de anomalia térmica por dia e mesorregião",
		Tags:        []string{"temperatura"},
	}, func(ctx context.Context, in *daysOnly90Input) (*struct{ Body AnomaliaResponse }, error) {
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableDaily)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body AnomaliaResponse }{Body: AnomaliaResponse{Rows: []AnomaliaRow{}}}, nil
		}
		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []anomaliaBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT date, mesoregion, ROUND(AVG(temp_anomaly_c), 2) AS anomaly
			FROM %s
			WHERE date >= DATE_SUB(@max_date, INTERVAL @days DAY)
			GROUP BY date, mesoregion
			ORDER BY date
		`, tbl), map[string]any{"max_date": anchorDate, "days": int64(in.Days)}, &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando anomalia", err)
		}
		out := make([]AnomaliaRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, AnomaliaRow{
				Date:       r.Date.Date.String(),
				Mesoregion: bq.NullStrPtr(r.Mesoregion),
				Anomaly:    bq.NullFloatPtr(r.Anomaly),
			})
		}
		return &struct{ Body AnomaliaResponse }{Body: AnomaliaResponse{Rows: out}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "temperatura-mapa",
		Method:      http.MethodGet,
		Path:        "/api/v1/temperatura/mapa",
		Summary:     "Agregado por município para o mapa coroplético de SC",
		Tags:        []string{"temperatura"},
	}, func(ctx context.Context, in *daysOnly90Input) (*struct{ Body MapaResponse }, error) {
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableDaily)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body MapaResponse }{Body: MapaResponse{Rows: []MapaRow{}}}, nil
		}
		dailyTbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		locsTbl, err := s.bq.Tbl(tableLocs, true)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []mapaBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT
			  f.city_name,
			  f.mesoregion,
			  ANY_VALUE(l.altitude_m)            AS altitude_m,
			  ROUND(AVG(f.temp_avg_c), 1)        AS temp_avg,
			  ROUND(AVG(f.temp_max_c), 1)        AS temp_max,
			  ROUND(AVG(f.temp_min_c), 1)        AS temp_min,
			  ROUND(SUM(f.precipitation_mm), 1)  AS precip_total
			FROM %s f
			LEFT JOIN %s l ON f.location_id = l.location_id
			WHERE f.date >= DATE_SUB(@max_date, INTERVAL @days DAY)
			GROUP BY f.city_name, f.mesoregion
			ORDER BY f.city_name
		`, dailyTbl, locsTbl), map[string]any{"max_date": anchorDate, "days": int64(in.Days)}, &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando mapa", err)
		}
		out := make([]MapaRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, MapaRow{
				CityName:    r.CityName,
				Mesoregion:  bq.NullStrPtr(r.Mesoregion),
				AltitudeM:   bq.NullFloatPtr(r.AltitudeM),
				TempAvg:     bq.NullFloatPtr(r.TempAvg),
				TempMax:     bq.NullFloatPtr(r.TempMax),
				TempMin:     bq.NullFloatPtr(r.TempMin),
				PrecipTotal: bq.NullFloatPtr(r.PrecipTotal),
			})
		}
		return &struct{ Body MapaResponse }{Body: MapaResponse{Rows: out}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "temperatura-sazonal",
		Method:      http.MethodGet,
		Path:        "/api/v1/temperatura/sazonal",
		Summary:     "Resumo climático por estação do Hemisfério Sul",
		Tags:        []string{"temperatura"},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body SazonalResponse }, error) {
		dailyTbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		dimTbl, err := s.bq.Tbl(tableDim, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []sazonalBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT
			  d.estacao,
			  ROUND(AVG(f.temp_max_c), 1)       AS temp_max_media,
			  ROUND(AVG(f.temp_avg_c), 1)       AS temp_media,
			  ROUND(AVG(f.temp_min_c), 1)       AS temp_min_media,
			  ROUND(AVG(f.temp_amplitude_c), 1) AS amplitude_media,
			  ROUND(AVG(f.precipitation_mm), 2) AS precip_media_dia
			FROM %s f
			INNER JOIN %s d ON f.date = d.dt_data
			GROUP BY d.estacao
			ORDER BY CASE d.estacao
			  WHEN 'Verão' THEN 1
			  WHEN 'Outono' THEN 2
			  WHEN 'Inverno' THEN 3
			  ELSE 4
			END
		`, dailyTbl, dimTbl), nil, &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando sazonal", err)
		}
		out := make([]SazonalRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, SazonalRow{
				Estacao:        r.Estacao,
				TempMaxMedia:   bq.NullFloatPtr(r.TempMaxMedia),
				TempMedia:      bq.NullFloatPtr(r.TempMedia),
				TempMinMedia:   bq.NullFloatPtr(r.TempMinMedia),
				AmplitudeMedia: bq.NullFloatPtr(r.AmplitudeMedia),
				PrecipMediaDia: bq.NullFloatPtr(r.PrecipMediaDia),
			})
		}
		return &struct{ Body SazonalResponse }{Body: SazonalResponse{Rows: out}}, nil
	})
}
