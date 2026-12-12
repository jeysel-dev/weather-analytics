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

type AlertasResumoResponse struct {
	Total    int64 `json:"total"`
	Critical int64 `json:"critical"`
	High     int64 `json:"high"`
	Medium   int64 `json:"medium"`
	Low      int64 `json:"low"`
}

type PorTipoRow struct {
	AlertType   string `json:"alert_type"`
	AlertTypePT string `json:"alert_type_pt"`
	Severity    string `json:"severity"`
	SeverityPT  string `json:"severity_pt"`
	Qtd         int64  `json:"qtd"`
}

type PorTipoResponse struct {
	Rows []PorTipoRow `json:"rows"`
}

type AlertasMunicipioRow struct {
	CityName   string  `json:"city_name"`
	Mesoregion *string `json:"mesoregion"`
	Alertas    int64   `json:"alertas"`
}

type AlertasMunicipiosResponse struct {
	Rows []AlertasMunicipioRow `json:"rows"`
}

type AlertaRecenteRow struct {
	Date        string   `json:"date"`
	CityName    string   `json:"city_name"`
	Mesoregion  *string  `json:"mesoregion"`
	AlertType   string   `json:"alert_type"`
	AlertTypePT string   `json:"alert_type_pt"`
	Severity    string   `json:"severity"`
	SeverityPT  string   `json:"severity_pt"`
	TempMax     *float64 `json:"temp_max"`
	Anomalia    *float64 `json:"anomalia"`
	Precip      *float64 `json:"precip"`
	VentoMax    *float64 `json:"vento_max"`
	UVIndexMax  *float64 `json:"uv_index_max"`
}

type AlertasRecentesResponse struct {
	Rows []AlertaRecenteRow `json:"rows"`
}

type alertasInput struct {
	Days     int    `query:"days" default:"7" minimum:"7" maximum:"60"`
	Meso     string `query:"meso"`
	Severity string `query:"severity" enum:",critical,high,medium,low"`
}

type alertasResumoBQRow struct {
	Total    int64 `bigquery:"total"`
	Critical int64 `bigquery:"critical"`
	High     int64 `bigquery:"high"`
	Medium   int64 `bigquery:"medium"`
	Low      int64 `bigquery:"low"`
}

type porTipoBQRow struct {
	AlertType string `bigquery:"alert_type"`
	Severity  string `bigquery:"severity"`
	Qtd       int64  `bigquery:"qtd"`
}

type alertasMunicipioBQRow struct {
	CityName   string              `bigquery:"city_name"`
	Mesoregion bigquery.NullString `bigquery:"mesoregion"`
	Alertas    int64               `bigquery:"alertas"`
}

type alertaRecenteBQRow struct {
	Date       bigquery.NullDate    `bigquery:"date"`
	CityName   string               `bigquery:"city_name"`
	Mesoregion bigquery.NullString  `bigquery:"mesoregion"`
	AlertType  string               `bigquery:"alert_type"`
	Severity   string               `bigquery:"severity"`
	TempMax    bigquery.NullFloat64 `bigquery:"temp_max"`
	Anomalia   bigquery.NullFloat64 `bigquery:"anomalia"`
	Precip     bigquery.NullFloat64 `bigquery:"precip"`
	VentoMax   bigquery.NullFloat64 `bigquery:"vento_max"`
	UVIndexMax bigquery.NullFloat64 `bigquery:"uv_index_max"`
}

func (s *Service) alertasBaseWhere(ctx context.Context, in *alertasInput) (string, map[string]any, error) {
	clause := "date >= DATE_SUB(@max_date, INTERVAL @days DAY)"
	params := map[string]any{"days": int64(in.Days)}
	mesoClause, mesoParams, err := s.mesoFilter(ctx, in.Meso)
	if err != nil {
		return "", nil, err
	}
	if mesoClause != "" {
		clause += "\n          " + mesoClause
		params = mergeParams(params, mesoParams)
	}
	if in.Severity != "" {
		clause += "\n          AND severity = @severity"
		params["severity"] = in.Severity
	}
	return clause, params, nil
}

func (s *Service) registerAlertas(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "alertas-resumo",
		Method:      http.MethodGet,
		Path:        "/api/v1/alertas/resumo",
		Summary:     "KPIs de alertas por severidade",
		Tags:        []string{"alertas"},
	}, func(ctx context.Context, in *alertasInput) (*struct{ Body AlertasResumoResponse }, error) {
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableAlerts)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body AlertasResumoResponse }{}, nil
		}
		where, params, err := s.alertasBaseWhere(ctx, in)
		if err != nil {
			return nil, err
		}
		tbl, err := s.bq.Tbl(tableAlerts, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []alertasResumoBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT
			  COUNT(*)                       AS total,
			  COUNTIF(severity = 'critical') AS critical,
			  COUNTIF(severity = 'high')     AS high,
			  COUNTIF(severity = 'medium')   AS medium,
			  COUNTIF(severity = 'low')      AS low
			FROM %s
			WHERE %s
		`, tbl, where), mergeParams(params, map[string]any{"max_date": anchorDate}), &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando resumo alertas", err)
		}
		if len(rows) == 0 {
			return &struct{ Body AlertasResumoResponse }{}, nil
		}
		r := rows[0]
		return &struct{ Body AlertasResumoResponse }{
			Body: AlertasResumoResponse{
				Total: r.Total, Critical: r.Critical, High: r.High, Medium: r.Medium, Low: r.Low,
			},
		}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "alertas-por-tipo",
		Method:      http.MethodGet,
		Path:        "/api/v1/alertas/por-tipo",
		Summary:     "Contagem de alertas por tipo e severidade",
		Tags:        []string{"alertas"},
	}, func(ctx context.Context, in *alertasInput) (*struct{ Body PorTipoResponse }, error) {
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableAlerts)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body PorTipoResponse }{Body: PorTipoResponse{Rows: []PorTipoRow{}}}, nil
		}
		where, params, err := s.alertasBaseWhere(ctx, in)
		if err != nil {
			return nil, err
		}
		tbl, err := s.bq.Tbl(tableAlerts, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []porTipoBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT alert_type, severity, COUNT(*) AS qtd
			FROM %s
			WHERE %s
			GROUP BY alert_type, severity
			ORDER BY qtd DESC
		`, tbl, where), mergeParams(params, map[string]any{"max_date": anchorDate}), &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando alertas por tipo", err)
		}
		out := make([]PorTipoRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, PorTipoRow{
				AlertType:   r.AlertType,
				AlertTypePT: labels.TranslateAlertType(r.AlertType),
				Severity:    r.Severity,
				SeverityPT:  labels.TranslateSeverity(r.Severity),
				Qtd:         r.Qtd,
			})
		}
		return &struct{ Body PorTipoResponse }{Body: PorTipoResponse{Rows: out}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "alertas-municipios",
		Method:      http.MethodGet,
		Path:        "/api/v1/alertas/municipios",
		Summary:     "Municípios com mais alertas no período",
		Tags:        []string{"alertas"},
	}, func(ctx context.Context, in *alertasInput) (*struct{ Body AlertasMunicipiosResponse }, error) {
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableAlerts)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body AlertasMunicipiosResponse }{Body: AlertasMunicipiosResponse{Rows: []AlertasMunicipioRow{}}}, nil
		}
		where, params, err := s.alertasBaseWhere(ctx, in)
		if err != nil {
			return nil, err
		}
		limit := int64(15)
		if in.Meso != "" && in.Meso != "Todas" {
			limit = 300
		}
		tbl, err := s.bq.Tbl(tableAlerts, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []alertasMunicipioBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT city_name, mesoregion, COUNT(*) AS alertas
			FROM %s
			WHERE %s
			GROUP BY city_name, mesoregion
			ORDER BY alertas DESC
			LIMIT @limit
		`, tbl, where), mergeParams(params, map[string]any{"max_date": anchorDate, "limit": limit}), &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando municípios com alertas", err)
		}
		out := make([]AlertasMunicipioRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, AlertasMunicipioRow{
				CityName:   r.CityName,
				Mesoregion: bq.NullStrPtr(r.Mesoregion),
				Alertas:    r.Alertas,
			})
		}
		return &struct{ Body AlertasMunicipiosResponse }{Body: AlertasMunicipiosResponse{Rows: out}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "alertas-recentes",
		Method:      http.MethodGet,
		Path:        "/api/v1/alertas/recentes",
		Summary:     "Até 200 alertas recentes ordenados por data DESC, severidade ASC",
		Tags:        []string{"alertas"},
	}, func(ctx context.Context, in *alertasInput) (*struct{ Body AlertasRecentesResponse }, error) {
		anchorStr, anchorDate, err := s.anchorDate(ctx, tableAlerts)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body AlertasRecentesResponse }{Body: AlertasRecentesResponse{Rows: []AlertaRecenteRow{}}}, nil
		}
		where, params, err := s.alertasBaseWhere(ctx, in)
		if err != nil {
			return nil, err
		}
		tbl, err := s.bq.Tbl(tableAlerts, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}
		var rows []alertaRecenteBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT
			  date, city_name, mesoregion, alert_type, severity,
			  ROUND(temp_max_c, 1)         AS temp_max,
			  ROUND(temp_anomaly_c, 1)     AS anomalia,
			  ROUND(precipitation_mm, 1)   AS precip,
			  ROUND(wind_speed_max_kmh, 1) AS vento_max,
			  uv_index_max
			FROM %s
			WHERE %s
			ORDER BY date DESC, severity ASC
			LIMIT 200
		`, tbl, where), mergeParams(params, map[string]any{"max_date": anchorDate}), &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando alertas recentes", err)
		}
		out := make([]AlertaRecenteRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, AlertaRecenteRow{
				Date:        r.Date.Date.String(),
				CityName:    r.CityName,
				Mesoregion:  bq.NullStrPtr(r.Mesoregion),
				AlertType:   r.AlertType,
				AlertTypePT: labels.TranslateAlertType(r.AlertType),
				Severity:    r.Severity,
				SeverityPT:  labels.TranslateSeverity(r.Severity),
				TempMax:     bq.NullFloatPtr(r.TempMax),
				Anomalia:    bq.NullFloatPtr(r.Anomalia),
				Precip:      bq.NullFloatPtr(r.Precip),
				VentoMax:    bq.NullFloatPtr(r.VentoMax),
				UVIndexMax:  bq.NullFloatPtr(r.UVIndexMax),
			})
		}
		return &struct{ Body AlertasRecentesResponse }{Body: AlertasRecentesResponse{Rows: out}}, nil
	})
}
