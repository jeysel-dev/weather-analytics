package handlers

import (
	"context"
	"fmt"
	"net/http"

	"cloud.google.com/go/bigquery"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel-dev/weather-analytics/api/internal/bq"
	"github.com/jeysel-dev/weather-analytics/api/internal/labels"
)

type CidadeMeta struct {
	CityName   string   `json:"city_name"`
	Mesoregion *string  `json:"mesoregion"`
	Latitude   *float64 `json:"latitude"`
	Longitude  *float64 `json:"longitude"`
	AltitudeM  *float64 `json:"altitude_m"`
}

type CidadeClimaRow struct {
	Date               string   `json:"date"`
	TempMaxC           *float64 `json:"temp_max_c"`
	TempMinC           *float64 `json:"temp_min_c"`
	TempAvgC           *float64 `json:"temp_avg_c"`
	TempAnomalyC       *float64 `json:"temp_anomaly_c"`
	PrecipitationMM    *float64 `json:"precipitation_mm"`
	PrecipitationClass *string  `json:"precipitation_class"`
	WindSpeedMaxKmh    *float64 `json:"wind_speed_max_kmh"`
	UVIndexMax         *float64 `json:"uv_index_max"`
}

type CidadeClimaResumo struct {
	TempMaxMean     *float64 `json:"temp_max_mean"`
	TempMinMean     *float64 `json:"temp_min_mean"`
	TempAnomalyMean *float64 `json:"temp_anomaly_mean"`
	PrecipTotal     *float64 `json:"precip_total"`
	DiasChuva       int      `json:"dias_chuva"`
	DiasTotal       int      `json:"dias_total"`
}

type CidadeClimaResponse struct {
	Resumo *CidadeClimaResumo `json:"resumo"`
	Rows   []CidadeClimaRow   `json:"rows"`
}

type CidadeAlertaRow struct {
	Date        string   `json:"date"`
	AlertType   string   `json:"alert_type"`
	AlertTypePT string   `json:"alert_type_pt"`
	Severity    string   `json:"severity"`
	SeverityPT  string   `json:"severity_pt"`
	TempMax     *float64 `json:"temp_max"`
	Anomalia    *float64 `json:"anomalia"`
	Precip      *float64 `json:"precip"`
	Vento       *float64 `json:"vento"`
	UVIndexMax  *float64 `json:"uv_index_max"`
}

type CidadeAlertasResponse struct {
	Rows []CidadeAlertaRow `json:"rows"`
}

type cidadeMetaBQRow struct {
	CityName   string               `bigquery:"city_name"`
	Mesoregion bigquery.NullString  `bigquery:"mesoregion"`
	Latitude   bigquery.NullFloat64 `bigquery:"latitude"`
	Longitude  bigquery.NullFloat64 `bigquery:"longitude"`
	AltitudeM  bigquery.NullFloat64 `bigquery:"altitude_m"`
}

type cidadeClimaBQRow struct {
	Date               bigquery.NullDate    `bigquery:"date"`
	TempMaxC           bigquery.NullFloat64 `bigquery:"temp_max_c"`
	TempMinC           bigquery.NullFloat64 `bigquery:"temp_min_c"`
	TempAvgC           bigquery.NullFloat64 `bigquery:"temp_avg_c"`
	TempAnomalyC       bigquery.NullFloat64 `bigquery:"temp_anomaly_c"`
	PrecipitationMM    bigquery.NullFloat64 `bigquery:"precipitation_mm"`
	PrecipitationClass bigquery.NullString  `bigquery:"precipitation_class"`
	WindSpeedMaxKmh    bigquery.NullFloat64 `bigquery:"wind_speed_max_kmh"`
	UVIndexMax         bigquery.NullFloat64 `bigquery:"uv_index_max"`
}

type cidadeAlertaBQRow struct {
	Date       bigquery.NullDate    `bigquery:"date"`
	AlertType  string               `bigquery:"alert_type"`
	Severity   string               `bigquery:"severity"`
	TempMax    bigquery.NullFloat64 `bigquery:"temp_max"`
	Anomalia   bigquery.NullFloat64 `bigquery:"anomalia"`
	Precip     bigquery.NullFloat64 `bigquery:"precip"`
	Vento      bigquery.NullFloat64 `bigquery:"vento"`
	UVIndexMax bigquery.NullFloat64 `bigquery:"uv_index_max"`
}

type cidadeQueryInput struct {
	City string `query:"city" required:"true" minLength:"1"`
	Days int    `query:"days" default:"90" minimum:"30" maximum:"365"`
}

func (s *Service) getCidadesMetaList(ctx context.Context) ([]CidadeMeta, error) {
	s.refMu.RLock()
	if s.cidadesMeta != nil {
		out := append([]CidadeMeta(nil), s.cidadesMeta...)
		s.refMu.RUnlock()
		return out, nil
	}
	s.refMu.RUnlock()

	tbl, err := s.bq.Tbl(tableLocs, true)
	if err != nil {
		return nil, err
	}
	var rows []cidadeMetaBQRow
	sql := fmt.Sprintf(`
		SELECT city_name, mesoregion,
		       ROUND(latitude, 4)  AS latitude,
		       ROUND(longitude, 4) AS longitude,
		       altitude_m
		FROM %s
		WHERE city_name IS NOT NULL
		ORDER BY city_name
	`, tbl)
	if err := s.bq.QueryInto(ctx, sql, nil, &rows); err != nil {
		return nil, err
	}
	out := make([]CidadeMeta, 0, len(rows))
	for _, r := range rows {
		out = append(out, CidadeMeta{
			CityName:   r.CityName,
			Mesoregion: bq.NullStrPtr(r.Mesoregion),
			Latitude:   bq.NullFloatPtr(r.Latitude),
			Longitude:  bq.NullFloatPtr(r.Longitude),
			AltitudeM:  bq.NullFloatPtr(r.AltitudeM),
		})
	}
	s.refMu.Lock()
	s.cidadesMeta = out
	s.refMu.Unlock()
	return append([]CidadeMeta(nil), out...), nil
}

func (s *Service) requireCidadeMeta(ctx context.Context, city string) error {
	list, err := s.getCidadesMetaList(ctx)
	if err != nil {
		return huma.Error500InternalServerError("erro consultando lista de municípios", err)
	}
	for _, c := range list {
		if c.CityName == city {
			return nil
		}
	}
	return huma.NewError(http.StatusNotFound, fmt.Sprintf("Município desconhecido: %q", city))
}

func meanPtrs(vals []*float64) *float64 {
	var sum float64
	var count int
	for _, v := range vals {
		if v != nil {
			sum += *v
			count++
		}
	}
	if count == 0 {
		return nil
	}
	m := round1(sum / float64(count))
	return &m
}

func buildCidadeResumo(rows []CidadeClimaRow) *CidadeClimaResumo {
	tMax := make([]*float64, 0, len(rows))
	tMin := make([]*float64, 0, len(rows))
	tAnom := make([]*float64, 0, len(rows))
	var precipSum float64
	var diasChuva int
	for _, r := range rows {
		tMax = append(tMax, r.TempMaxC)
		tMin = append(tMin, r.TempMinC)
		tAnom = append(tAnom, r.TempAnomalyC)
		if r.PrecipitationMM != nil {
			precipSum += *r.PrecipitationMM
			if *r.PrecipitationMM > 0 {
				diasChuva++
			}
		}
	}
	pTotal := round1(precipSum)
	return &CidadeClimaResumo{
		TempMaxMean:     meanPtrs(tMax),
		TempMinMean:     meanPtrs(tMin),
		TempAnomalyMean: meanPtrs(tAnom),
		PrecipTotal:     &pTotal,
		DiasChuva:       diasChuva,
		DiasTotal:       len(rows),
	}
}

func (s *Service) registerCidades(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "cidades-lista",
		Method:      http.MethodGet,
		Path:        "/api/v1/cidades/lista",
		Summary:     "Lista de municípios com metadados geográficos",
		Tags:        []string{"cidades"},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []CidadeMeta }, error) {
		list, err := s.getCidadesMetaList(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro consultando lista de municípios", err)
		}
		return &struct{ Body []CidadeMeta }{Body: list}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "cidades-clima",
		Method:      http.MethodGet,
		Path:        "/api/v1/cidades/clima",
		Summary:     "Série diária e resumo climático de um município",
		Tags:        []string{"cidades"},
	}, func(ctx context.Context, in *cidadeQueryInput) (*struct{ Body CidadeClimaResponse }, error) {
		if err := s.requireCidadeMeta(ctx, in.City); err != nil {
			return nil, err
		}
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableDaily)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body CidadeClimaResponse }{Body: CidadeClimaResponse{Rows: []CidadeClimaRow{}}}, nil
		}
		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []cidadeClimaBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT date, temp_max_c, temp_min_c, temp_avg_c, temp_anomaly_c,
			       precipitation_mm, precipitation_class, wind_speed_max_kmh, uv_index_max
			FROM %s
			WHERE city_name = @city
			  AND date >= DATE_SUB(@max_date, INTERVAL @days DAY)
			ORDER BY date
		`, tbl), map[string]any{"city": in.City, "max_date": anchorDate, "days": int64(in.Days)}, &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando clima da cidade", err)
		}
		if len(rows) == 0 {
			return &struct{ Body CidadeClimaResponse }{Body: CidadeClimaResponse{Rows: []CidadeClimaRow{}}}, nil
		}
		out := make([]CidadeClimaRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, CidadeClimaRow{
				Date:               r.Date.Date.String(),
				TempMaxC:           bq.NullFloatPtr(r.TempMaxC),
				TempMinC:           bq.NullFloatPtr(r.TempMinC),
				TempAvgC:           bq.NullFloatPtr(r.TempAvgC),
				TempAnomalyC:       bq.NullFloatPtr(r.TempAnomalyC),
				PrecipitationMM:    bq.NullFloatPtr(r.PrecipitationMM),
				PrecipitationClass: bq.NullStrPtr(r.PrecipitationClass),
				WindSpeedMaxKmh:    bq.NullFloatPtr(r.WindSpeedMaxKmh),
				UVIndexMax:         bq.NullFloatPtr(r.UVIndexMax),
			})
		}
		return &struct{ Body CidadeClimaResponse }{
			Body: CidadeClimaResponse{
				Resumo: buildCidadeResumo(out),
				Rows:   out,
			},
		}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "cidades-alertas",
		Method:      http.MethodGet,
		Path:        "/api/v1/cidades/alertas",
		Summary:     "Até 100 alertas recentes de um município",
		Tags:        []string{"cidades"},
	}, func(ctx context.Context, in *cidadeQueryInput) (*struct{ Body CidadeAlertasResponse }, error) {
		if err := s.requireCidadeMeta(ctx, in.City); err != nil {
			return nil, err
		}
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableAlerts)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body CidadeAlertasResponse }{Body: CidadeAlertasResponse{Rows: []CidadeAlertaRow{}}}, nil
		}
		tbl, err := s.bq.Tbl(tableAlerts, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []cidadeAlertaBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT date, alert_type, severity,
			       ROUND(temp_max_c, 1)         AS temp_max,
			       ROUND(temp_anomaly_c, 1)     AS anomalia,
			       ROUND(precipitation_mm, 1)   AS precip,
			       ROUND(wind_speed_max_kmh, 1) AS vento,
			       uv_index_max
			FROM %s
			WHERE city_name = @city
			  AND date >= DATE_SUB(@max_date, INTERVAL @days DAY)
			ORDER BY date DESC
			LIMIT 100
		`, tbl), map[string]any{"city": in.City, "max_date": anchorDate, "days": int64(in.Days)}, &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando alertas da cidade", err)
		}
		out := make([]CidadeAlertaRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, CidadeAlertaRow{
				Date:        r.Date.Date.String(),
				AlertType:   r.AlertType,
				AlertTypePT: labels.TranslateAlertType(r.AlertType),
				Severity:    r.Severity,
				SeverityPT:  labels.TranslateSeverity(r.Severity),
				TempMax:     bq.NullFloatPtr(r.TempMax),
				Anomalia:    bq.NullFloatPtr(r.Anomalia),
				Precip:      bq.NullFloatPtr(r.Precip),
				Vento:       bq.NullFloatPtr(r.Vento),
				UVIndexMax:  bq.NullFloatPtr(r.UVIndexMax),
			})
		}
		return &struct{ Body CidadeAlertasResponse }{Body: CidadeAlertasResponse{Rows: out}}, nil
	})
}
