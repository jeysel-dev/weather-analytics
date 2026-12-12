package handlers

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sync"

	"cloud.google.com/go/bigquery"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel-dev/weather-analytics/api/internal/bq"
)

const (
	tableDaily     = "mart_climate__daily_facts"
	tableMesoDaily = "mart_climate__mesoregion_daily"
	tableSeasonal  = "mart_climate__seasonal"
	tableAlerts    = "mart_climate__alerts"
	tableHourly    = "mart_climate__hourly_facts"
	tableDim       = "dim_datas"
	tableLocs      = "locations"
)

// Service concentra o acesso ao BigQuery e caches em memória de listas de referência
// compartilhados pelos 13 domínios /api/v1/*.
type Service struct {
	bq bq.QueryRunner

	refMu        sync.RWMutex
	mesorregioes []string
	cidades      []string
	hourlyCities []string
	cidadesMeta  []CidadeMeta
}

// NewService instancia o serviço de handlers.
func NewService(runner bq.QueryRunner) *Service {
	return &Service{bq: runner}
}

// RegisterAll registra todos os 13 domínios /api/v1/* no Huma v2.
func (s *Service) RegisterAll(api huma.API) {
	s.registerRef(api)
	s.registerTemperatura(api)
	s.registerPrecipitacao(api)
	s.registerAlertas(api)
	s.registerHorario(api)
	s.registerCidades(api)
	s.registerComparativo(api)
	s.registerRelatorioCidade(api)
	s.registerRelatorioMensal(api)
	s.registerRelatorioMacrorregiao(api)
	s.registerRelatorioExtremos(api)
	s.registerRelatorioChuvaAcumulada(api)
	s.registerRelatorioHorario(api)
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

// extractRepeatedQuery extrai parâmetros repetidos (?cidades=A&cidades=B) da URL
// preservando compatibilidade exata com FastAPI/Starlette.
func extractRepeatedQuery(u url.URL, key string) []string {
	vals := u.Query()[key]
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func (s *Service) requireMeso(ctx context.Context, meso string) error {
	list, err := s.getMesorregioesList(ctx)
	if err != nil {
		return huma.Error500InternalServerError("erro consultando mesorregiões", err)
	}
	for _, m := range list {
		if m == meso {
			return nil
		}
	}
	return huma.NewError(http.StatusNotFound, fmt.Sprintf("Mesorregião desconhecida: %q", meso))
}

func (s *Service) requireCidade(ctx context.Context, city string) error {
	list, err := s.getCidadesList(ctx)
	if err != nil {
		return huma.Error500InternalServerError("erro consultando cidades", err)
	}
	for _, c := range list {
		if c == city {
			return nil
		}
	}
	return huma.NewError(http.StatusNotFound, fmt.Sprintf("Município desconhecido: %q", city))
}

func (s *Service) mesoFilter(ctx context.Context, meso string) (string, map[string]any, error) {
	if meso == "" || meso == "Todas" {
		return "", nil, nil
	}
	if err := s.requireMeso(ctx, meso); err != nil {
		return "", nil, err
	}
	return "AND mesoregion = @meso", map[string]any{"meso": meso}, nil
}

func (s *Service) cidadeFilter(ctx context.Context, city string) (string, map[string]any, error) {
	if city == "" || city == "Todas" {
		return "", nil, nil
	}
	if err := s.requireCidade(ctx, city); err != nil {
		return "", nil, err
	}
	return "AND city_name = @cidade", map[string]any{"cidade": city}, nil
}

func mergeParams(base map[string]any, extras ...map[string]any) map[string]any {
	out := make(map[string]any, len(base)+4)
	for k, v := range base {
		out[k] = v
	}
	for _, e := range extras {
		for k, v := range e {
			out[k] = v
		}
	}
	return out
}

func (s *Service) anchorDate(ctx context.Context, table string) (*string, any, error) {
	anchor, err := s.bq.MaxDate(ctx, table)
	if err != nil {
		return nil, nil, huma.Error500InternalServerError("erro consultando max_date", err)
	}
	if anchor == nil {
		return nil, nil, nil
	}
	cd, err := bq.ParseCivilDate(*anchor)
	if err != nil {
		return nil, nil, huma.Error500InternalServerError("data âncora inválida", err)
	}
	return anchor, cd, nil
}

func (s *Service) requireHourlyCity(ctx context.Context, city string) error {
	list, err := s.getHourlyCidadesList(ctx)
	if err != nil {
		return huma.Error500InternalServerError("erro consultando cidades horárias", err)
	}
	for _, c := range list {
		if c == city {
			return nil
		}
	}
	return huma.NewError(http.StatusNotFound, fmt.Sprintf("Sem dado horário para o município: %q", city))
}

type maxDateRow struct {
	MaxDate bigquery.NullDate `bigquery:"max_date"`
}

func (s *Service) maxDateForHourly(ctx context.Context, city string) (*string, any, error) {
	tbl, err := s.bq.Tbl(tableHourly, false)
	if err != nil {
		return nil, nil, huma.Error500InternalServerError("erro montando tabela", err)
	}
	var rows []maxDateRow
	if err := s.bq.QueryInto(
		ctx,
		fmt.Sprintf("SELECT MAX(date) AS max_date FROM %s WHERE city_name = @city", tbl),
		map[string]any{"city": city},
		&rows,
	); err != nil {
		return nil, nil, huma.Error500InternalServerError("erro consultando max_date horário", err)
	}
	if len(rows) == 0 || !rows[0].MaxDate.Valid {
		return nil, nil, nil
	}
	str := rows[0].MaxDate.Date.String()
	return &str, rows[0].MaxDate.Date, nil
}
