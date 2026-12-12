package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
)

type fakeBQ struct {
	maxDates map[string]*string
	minDates map[string]*string
	queryFn  func(sql string, params map[string]any, dest any) error
}

func (f *fakeBQ) Tbl(name string, seeds bool) (string, error) {
	ds := "marts"
	if seeds {
		ds = "seeds"
	}
	return fmt.Sprintf("`test-proj.%s.%s`", ds, name), nil
}

func (f *fakeBQ) QueryInto(_ context.Context, sql string, params map[string]any, dest any) error {
	if f.queryFn != nil {
		return f.queryFn(sql, params, dest)
	}
	return nil
}

func (f *fakeBQ) MaxDate(_ context.Context, table string) (*string, error) {
	return f.maxDates[table], nil
}

func (f *fakeBQ) MinDate(_ context.Context, table string) (*string, error) {
	return f.minDates[table], nil
}

func (f *fakeBQ) Ready(_ context.Context) error { return nil }

func (f *fakeBQ) Close() error { return nil }

func assignSlice[T any](dest any, items []T) error {
	ptr, ok := dest.(*[]T)
	if !ok {
		return fmt.Errorf("tipo inesperado: esperado *[]%T, obtido %T", *new(T), dest)
	}
	*ptr = items
	return nil
}

func strP(s string) *string { return &s }

func setupTestAPI(t *testing.T, runner *fakeBQ) http.Handler {
	t.Helper()
	r := chi.NewRouter()
	humaCfg := huma.DefaultConfig("Weather Analytics — API", "1.0.0")
	api := humachi.New(r, humaCfg)
	svc := NewService(runner)
	svc.RegisterAll(api)
	return r
}

func defaultFakeBQ() *fakeBQ {
	d := civil.Date{Year: 2026, Month: 9, Day: 1}
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)

	return &fakeBQ{
		maxDates: map[string]*string{
			tableDaily:  strP("2026-09-01"),
			tableAlerts: strP("2026-09-01"),
		},
		minDates: map[string]*string{
			tableDaily:  strP("2025-01-01"),
			tableAlerts: strP("2025-01-01"),
		},
		queryFn: func(sql string, params map[string]any, dest any) error {
			switch dest.(type) {
			case *[]mesoRow:
				return assignSlice(dest, []mesoRow{{Mesoregion: "Grande Florianópolis"}, {Mesoregion: "Norte"}})
			case *[]cityNameRow:
				return assignSlice(dest, []cityNameRow{{CityName: "Florianópolis"}, {CityName: "Herval d'Oeste"}, {CityName: "Joinville"}})
			case *[]pipelineHealthBQRow:
				return assignSlice(dest, []pipelineHealthBQRow{{
					LastExtractedAt:  bigquery.NullTimestamp{Timestamp: now, Valid: true},
					TotalDailyRows:   bigquery.NullInt64{Int64: 1000, Valid: true},
					CitiesOnLastDate: bigquery.NullInt64{Int64: 295, Valid: true},
				}})
			case *[]tempRankingBQRow:
				return assignSlice(dest, []tempRankingBQRow{{
					CityName:   "Florianópolis",
					Mesoregion: bigquery.NullString{StringVal: "Grande Florianópolis", Valid: true},
					Media:      bigquery.NullFloat64{Float64: 27.4, Valid: true},
				}})
			case *[]tendenciaBQRow:
				return assignSlice(dest, []tendenciaBQRow{{
					Date:       bigquery.NullDate{Date: d, Valid: true},
					Mesoregion: bigquery.NullString{StringVal: "Grande Florianópolis", Valid: true},
					TempAvg:    bigquery.NullFloat64{Float64: 21.5, Valid: true},
				}})
			case *[]anomaliaBQRow:
				return assignSlice(dest, []anomaliaBQRow{{
					Date:       bigquery.NullDate{Date: d, Valid: true},
					Mesoregion: bigquery.NullString{StringVal: "Grande Florianópolis", Valid: true},
					Anomaly:    bigquery.NullFloat64{Float64: 1.25, Valid: true},
				}})
			case *[]mapaBQRow:
				return assignSlice(dest, []mapaBQRow{{
					CityName:    "Florianópolis",
					Mesoregion:  bigquery.NullString{StringVal: "Grande Florianópolis", Valid: true},
					AltitudeM:   bigquery.NullFloat64{Float64: 10, Valid: true},
					TempAvg:     bigquery.NullFloat64{Float64: 22.0, Valid: true},
					TempMax:     bigquery.NullFloat64{Float64: 27.0, Valid: true},
					TempMin:     bigquery.NullFloat64{Float64: 17.0, Valid: true},
					PrecipTotal: bigquery.NullFloat64{Float64: 15.5, Valid: true},
				}})
			case *[]sazonalBQRow:
				return assignSlice(dest, []sazonalBQRow{{
					Estacao:        "Verão",
					TempMaxMedia:   bigquery.NullFloat64{Float64: 29.1, Valid: true},
					TempMedia:      bigquery.NullFloat64{Float64: 24.5, Valid: true},
					TempMinMedia:   bigquery.NullFloat64{Float64: 20.0, Valid: true},
					AmplitudeMedia: bigquery.NullFloat64{Float64: 9.1, Valid: true},
					PrecipMediaDia: bigquery.NullFloat64{Float64: 5.2, Valid: true},
				}})
			case *[]precipRankingBQRow:
				return assignSlice(dest, []precipRankingBQRow{{
					CityName:   "Joinville",
					Mesoregion: bigquery.NullString{StringVal: "Norte", Valid: true},
					TotalMM:    bigquery.NullFloat64{Float64: 84.2, Valid: true},
					DiasChuva:  4,
				}})
			case *[]intensidadeBQRow:
				return assignSlice(dest, []intensidadeBQRow{{
					PrecipitationClass: bigquery.NullString{StringVal: "heavy", Valid: true},
					Qtd:                12,
				}})
			case *[]precipHeatmapBQRow:
				return assignSlice(dest, []precipHeatmapBQRow{{
					Date:       bigquery.NullDate{Date: d, Valid: true},
					Mesoregion: bigquery.NullString{StringVal: "Norte", Valid: true},
					AvgPrecip:  bigquery.NullFloat64{Float64: 12.3, Valid: true},
				}})
			case *[]alertasResumoBQRow:
				return assignSlice(dest, []alertasResumoBQRow{{Total: 5, Critical: 1, High: 2, Medium: 1, Low: 1}})
			case *[]porTipoBQRow:
				return assignSlice(dest, []porTipoBQRow{{AlertType: "heavy_rain", Severity: "high", Qtd: 3}})
			case *[]alertasMunicipioBQRow:
				return assignSlice(dest, []alertasMunicipioBQRow{{CityName: "Joinville", Alertas: 3}})
			case *[]alertaRecenteBQRow:
				return assignSlice(dest, []alertaRecenteBQRow{{
					Date:      bigquery.NullDate{Date: d, Valid: true},
					CityName:  "Joinville",
					AlertType: "heavy_rain",
					Severity:  "critical",
					Precip:    bigquery.NullFloat64{Float64: 65.0, Valid: true},
				}})
			case *[]maxDateRow:
				return assignSlice(dest, []maxDateRow{{MaxDate: bigquery.NullDate{Date: d, Valid: true}}})
			case *[]horarioSerieBQRow:
				return assignSlice(dest, []horarioSerieBQRow{{
					ObservedAt:   now,
					TemperatureC: bigquery.NullFloat64{Float64: 22.5, Valid: true},
				}})
			case *[]padrao24hBQRow:
				return assignSlice(dest, []padrao24hBQRow{{
					Hour:    12,
					AvgTemp: bigquery.NullFloat64{Float64: 25.0, Valid: true},
				}})
			case *[]cidadeMetaBQRow:
				return assignSlice(dest, []cidadeMetaBQRow{{
					CityName:   "Florianópolis",
					Mesoregion: bigquery.NullString{StringVal: "Grande Florianópolis", Valid: true},
					Latitude:   bigquery.NullFloat64{Float64: -27.5954, Valid: true},
					Longitude:  bigquery.NullFloat64{Float64: -48.5480, Valid: true},
					AltitudeM:  bigquery.NullFloat64{Float64: 10.0, Valid: true},
				}})
			case *[]cidadeClimaBQRow:
				return assignSlice(dest, []cidadeClimaBQRow{{
					Date:            bigquery.NullDate{Date: d, Valid: true},
					TempMaxC:        bigquery.NullFloat64{Float64: 28.0, Valid: true},
					TempMinC:        bigquery.NullFloat64{Float64: 18.0, Valid: true},
					PrecipitationMM: bigquery.NullFloat64{Float64: 10.0, Valid: true},
				}})
			case *[]cidadeAlertaBQRow:
				return assignSlice(dest, []cidadeAlertaBQRow{{
					Date:      bigquery.NullDate{Date: d, Valid: true},
					AlertType: "heat_anomaly",
					Severity:  "medium",
				}})
			case *[]cmpSerieBQRow:
				return assignSlice(dest, []cmpSerieBQRow{
					{Date: bigquery.NullDate{Date: d, Valid: true}, CityName: "Florianópolis", Valor: bigquery.NullFloat64{Float64: 28.0, Valid: true}},
					{Date: bigquery.NullDate{Date: d, Valid: true}, CityName: "Joinville", Valor: bigquery.NullFloat64{Float64: 26.0, Valid: true}},
				})
			case *[]chuvaHeatmapBQRow:
				return assignSlice(dest, []chuvaHeatmapBQRow{{
					Date:            bigquery.NullDate{Date: d, Valid: true},
					CityName:        "Joinville",
					PrecipitationMM: bigquery.NullFloat64{Float64: 20.0, Valid: true},
				}})
			case *[]dateOnlyBQRow:
				return assignSlice(dest, []dateOnlyBQRow{{Date: bigquery.NullDate{Date: d, Valid: true}}})
			case *[]perfilHoraBQRow:
				return assignSlice(dest, []perfilHoraBQRow{{Hour: 12, Temp: bigquery.NullFloat64{Float64: 26.0, Valid: true}}})
			case *[]histHoraBQRow:
				return assignSlice(dest, []histHoraBQRow{{Hour: 12, AvgTemp: bigquery.NullFloat64{Float64: 24.0, Valid: true}}})
			case *[]relCidadeGroupingBQRow:
				return assignSlice(dest, []relCidadeGroupingBQRow{
					{
						GCidade:    0,
						GDia:       0,
						CityName:   bigquery.NullString{StringVal: "Florianópolis", Valid: true},
						Date:       bigquery.NullDate{Date: d, Valid: true},
						DiaTempMax: bigquery.NullFloat64{Float64: 28.47, Valid: true},
						DiaTempMin: bigquery.NullFloat64{Float64: 17.83, Valid: true},
						DiaPrecip:  bigquery.NullFloat64{Float64: 12.34, Valid: true},
						DiaVento:   bigquery.NullFloat64{Float64: 31.25, Valid: true},
					},
					{
						GCidade:         0,
						GDia:            1,
						CityName:        bigquery.NullString{StringVal: "Florianópolis", Valid: true},
						TempMaxima:      bigquery.NullFloat64{Float64: 28.5, Valid: true},
						TempMaximaMedia: bigquery.NullFloat64{Float64: 28.5, Valid: true},
						TempMinima:      bigquery.NullFloat64{Float64: 17.8, Valid: true},
						TempMinimaMedia: bigquery.NullFloat64{Float64: 17.8, Valid: true},
						PrecipAcumulada: bigquery.NullFloat64{Float64: 12.3, Valid: true},
						VentoMaximo:     bigquery.NullFloat64{Float64: 31.3, Valid: true},
					},
					{
						GCidade:         1,
						GDia:            1,
						TempMaxima:      bigquery.NullFloat64{Float64: 28.5, Valid: true},
						TempMaximaMedia: bigquery.NullFloat64{Float64: 28.5, Valid: true},
						TempMinima:      bigquery.NullFloat64{Float64: 17.8, Valid: true},
						TempMinimaMedia: bigquery.NullFloat64{Float64: 17.8, Valid: true},
						PrecipAcumulada: bigquery.NullFloat64{Float64: 12.3, Valid: true},
						VentoMaximo:     bigquery.NullFloat64{Float64: 31.3, Valid: true},
					},
				})
			case *[]mesBQRow:
				return assignSlice(dest, []mesBQRow{{
					YearMonth:    "2026-09",
					CityName:     "Florianópolis",
					TempMaxMedia: bigquery.NullFloat64{Float64: 27.0, Valid: true},
				}})
			case *[]mensalSubBQRow:
				return assignSlice(dest, []mensalSubBQRow{{
					CityName:     "Florianópolis",
					TempMaxMedia: bigquery.NullFloat64{Float64: 27.0, Valid: true},
				}})
			case *[]mensalTotalBQRow:
				return assignSlice(dest, []mensalTotalBQRow{{
					TempMaxMedia: bigquery.NullFloat64{Float64: 27.0, Valid: true},
				}})
			case *[]macroClimaBQRow:
				return assignSlice(dest, []macroClimaBQRow{{
					Mesoregion:   "Norte",
					Municipios:   26,
					TempMaxMedia: bigquery.NullFloat64{Float64: 26.5, Valid: true},
				}})
			case *[]macroAlertaBQRow:
				return assignSlice(dest, []macroAlertaBQRow{{Mesoregion: "Norte", Alertas: 4}})
			case *[]macroTotalBQRow:
				return assignSlice(dest, []macroTotalBQRow{{
					Municipios:   295,
					TempMaxMedia: bigquery.NullFloat64{Float64: 25.0, Valid: true},
				}})
			case *[]extremosBQRow:
				return assignSlice(dest, []extremosBQRow{{
					MaiorTempMax: &extremoRecBQ{
						CityName: bigquery.NullString{StringVal: "Joinville", Valid: true},
						Date:     bigquery.NullDate{Date: d, Valid: true},
						Valor:    bigquery.NullFloat64{Float64: 38.4, Valid: true},
					},
				}})
			case *[]chuvaAcumuladaBQRow:
				return assignSlice(dest, []chuvaAcumuladaBQRow{{
					CityName:        "Joinville",
					PrecipAcumulada: bigquery.NullFloat64{Float64: 120.5, Valid: true},
					DiasChuva:       8,
				}})
			case *[]relHorarioAggBQRow:
				return assignSlice(dest, []relHorarioAggBQRow{{
					TempMaxV:  bigquery.NullFloat64{Float64: 31.0, Valid: true},
					TempMaxAt: bigquery.NullString{StringVal: "01/09/2026 15h", Valid: true},
				}})
			case *[]relHorarioDiaBQRow:
				return assignSlice(dest, []relHorarioDiaBQRow{{
					Date:    bigquery.NullDate{Date: d, Valid: true},
					TempMax: bigquery.NullFloat64{Float64: 31.0, Valid: true},
				}})
			default:
				return fmt.Errorf("tipo dest não mockado: %v", reflect.TypeOf(dest))
			}
		},
	}
}

func TestAll13DomainsAndOpenAPI(t *testing.T) {
	h := setupTestAPI(t, defaultFakeBQ())

	endpoints := []string{
		"/openapi.json",
		"/docs",
		// 1. ref
		"/api/v1/ref/mesorregioes",
		"/api/v1/ref/cidades",
		"/api/v1/ref/daily-meta",
		"/api/v1/ref/alerts-meta",
		"/api/v1/ref/pipeline-health",
		// 2. temperatura
		"/api/v1/temperatura/rankings?days=7",
		"/api/v1/temperatura/tendencia-mesorregiao?days=7&meso=Norte",
		"/api/v1/temperatura/anomalia?days=14",
		"/api/v1/temperatura/mapa?days=7",
		"/api/v1/temperatura/sazonal",
		// 3. precipitacao
		"/api/v1/precipitacao/ranking?days=7",
		"/api/v1/precipitacao/intensidade?days=7",
		"/api/v1/precipitacao/heatmap-mesorregiao?days=7",
		// 4. alertas
		"/api/v1/alertas/resumo?days=7",
		"/api/v1/alertas/por-tipo?days=7&severity=high",
		"/api/v1/alertas/municipios?days=7",
		"/api/v1/alertas/recentes?days=7",
		// 5. horario
		"/api/v1/horario/cidades",
		"/api/v1/horario/serie?city=Florian%C3%B3polis&days=7",
		"/api/v1/horario/padrao-24h?city=Florian%C3%B3polis&days=7",
		// 6. cidades
		"/api/v1/cidades/lista",
		"/api/v1/cidades/clima?city=Florian%C3%B3polis&days=90",
		"/api/v1/cidades/alertas?city=Florian%C3%B3polis&days=90",
		// 7. comparativo
		"/api/v1/comparativo/cidades-serie?cities=Florian%C3%B3polis&cities=Joinville&metric=temp_max&days=30",
		"/api/v1/comparativo/chuva-heatmap?meso=Norte&days=30",
		"/api/v1/comparativo/datas-disponiveis?city=Florian%C3%B3polis",
		"/api/v1/comparativo/dia-vs-historico?city=Florian%C3%B3polis&date=2026-09-01",
		// 8. relatorio-cidade
		"/api/v1/relatorio-cidade/dados?cidades=Florian%C3%B3polis&inicio=2026-08-01&fim=2026-09-01",
		// 9. relatorio-mensal
		"/api/v1/relatorio-mensal/dados?cidades=Florian%C3%B3polis&inicio=2026-08&fim=2026-09",
		// 10. relatorio-macrorregiao
		"/api/v1/relatorio-macrorregiao/dados?dias=30",
		// 11. relatorio-extremos
		"/api/v1/relatorio-extremos/dados?dias=30",
		// 12. relatorio-chuva-acumulada
		"/api/v1/relatorio-chuva-acumulada/dados?dias=30&meso=Norte",
		// 13. relatorio-horario
		"/api/v1/relatorio-horario/dados?city=Florian%C3%B3polis&days=7",
	}

	for _, ep := range endpoints {
		t.Run(ep, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, ep, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s retornou %d: %s", ep, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestAlertasTranslationAndValidationErrors(t *testing.T) {
	h := setupTestAPI(t, defaultFakeBQ())

	// Verifica tradução PT-BR em /api/v1/alertas/por-tipo
	req := httptest.NewRequest(http.MethodGet, "/api/v1/alertas/por-tipo?days=7", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d", rec.Code)
	}
	var resp PorTipoResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if len(resp.Rows) != 1 || resp.Rows[0].AlertTypePT != "Chuva Forte" || resp.Rows[0].SeverityPT != "Alta" {
		t.Fatalf("tradução inesperada: %+v", resp.Rows)
	}

	// Mesorregião inexistente -> 404
	req404 := httptest.NewRequest(http.MethodGet, "/api/v1/temperatura/rankings?meso=Inexistente", nil)
	rec404 := httptest.NewRecorder()
	h.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("esperado 404 para mesorregião desconhecida, obtido %d", rec404.Code)
	}

	// Comparativo com 1 cidade -> 422
	req422 := httptest.NewRequest(http.MethodGet, "/api/v1/comparativo/cidades-serie?cities=Florian%C3%B3polis", nil)
	rec422 := httptest.NewRecorder()
	h.ServeHTTP(rec422, req422)
	if rec422.Code != http.StatusUnprocessableEntity {
		t.Fatalf("esperado 422 para <2 cidades, obtido %d: %s", rec422.Code, rec422.Body.String())
	}

	// Relatório cidade com inicio > fim -> 422
	reqInv := httptest.NewRequest(http.MethodGet, "/api/v1/relatorio-cidade/dados?cidades=Florian%C3%B3polis&inicio=2026-09-10&fim=2026-09-01", nil)
	recInv := httptest.NewRecorder()
	h.ServeHTTP(recInv, reqInv)
	if recInv.Code != http.StatusUnprocessableEntity {
		t.Fatalf("esperado 422 para inicio > fim, obtido %d", recInv.Code)
	}

	// OpenAPI 3.1 check
	reqOAPI := httptest.NewRequest(http.MethodGet, "/openapi.json", nil)
	recOAPI := httptest.NewRecorder()
	h.ServeHTTP(recOAPI, reqOAPI)
	if !strings.Contains(recOAPI.Body.String(), `"openapi":"3.1.0"`) {
		t.Fatalf("esperado OpenAPI 3.1.0 no /openapi.json")
	}
}

func TestOpenAPIInventoryCoverage(t *testing.T) {
	h := setupTestAPI(t, defaultFakeBQ())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200 em /openapi.json, obtido %d", rec.Code)
	}

	var spec struct {
		Paths map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &spec); err != nil {
		t.Fatalf("OpenAPI inválido: %v", err)
	}

	covered := map[string]bool{
		"/api/v1/ref/mesorregioes":                  true,
		"/api/v1/ref/cidades":                       true,
		"/api/v1/ref/daily-meta":                    true,
		"/api/v1/ref/alerts-meta":                   true,
		"/api/v1/ref/pipeline-health":               true,
		"/api/v1/temperatura/rankings":              true,
		"/api/v1/temperatura/tendencia-mesorregiao": true,
		"/api/v1/temperatura/anomalia":              true,
		"/api/v1/temperatura/mapa":                  true,
		"/api/v1/temperatura/sazonal":               true,
		"/api/v1/precipitacao/ranking":              true,
		"/api/v1/precipitacao/intensidade":          true,
		"/api/v1/precipitacao/heatmap-mesorregiao":  true,
		"/api/v1/alertas/resumo":                    true,
		"/api/v1/alertas/por-tipo":                  true,
		"/api/v1/alertas/municipios":                true,
		"/api/v1/alertas/recentes":                  true,
		"/api/v1/horario/cidades":                   true,
		"/api/v1/horario/serie":                     true,
		"/api/v1/horario/padrao-24h":                true,
		"/api/v1/cidades/lista":                     true,
		"/api/v1/cidades/clima":                     true,
		"/api/v1/cidades/alertas":                   true,
		"/api/v1/comparativo/cidades-serie":         true,
		"/api/v1/comparativo/chuva-heatmap":         true,
		"/api/v1/comparativo/datas-disponiveis":     true,
		"/api/v1/comparativo/dia-vs-historico":      true,
		"/api/v1/relatorio-cidade/dados":            true,
		"/api/v1/relatorio-mensal/dados":            true,
		"/api/v1/relatorio-macrorregiao/dados":      true,
		"/api/v1/relatorio-extremos/dados":          true,
		"/api/v1/relatorio-chuva-acumulada/dados":   true,
		"/api/v1/relatorio-horario/dados":           true,
	}

	for path := range spec.Paths {
		if strings.HasPrefix(path, "/api/v1/") && !covered[path] {
			t.Errorf("endpoint registrado sem cobertura no inventário (spec 026): %s", path)
		}
	}
	if len(covered) != 33 {
		t.Fatalf("esperados 33 endpoints no inventário, obtido %d", len(covered))
	}
}

func TestRelatorioCidadeGroupingSetsSingleQueryAndUnroundedDias(t *testing.T) {
	base := defaultFakeBQ()
	var martQueries int
	origFn := base.queryFn
	base.queryFn = func(sql string, params map[string]any, dest any) error {
		if strings.Contains(sql, "GROUPING SETS") {
			martQueries++
		}
		return origFn(sql, params, dest)
	}

	h := setupTestAPI(t, base)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/api/v1/relatorio-cidade/dados?cidades=Florian%C3%B3polis&cidades=Herval%20d%27Oeste&inicio=2026-08-01&fim=2026-09-01",
		nil,
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
	}
	if martQueries != 1 {
		t.Fatalf("esperada exatamente 1 consulta com GROUPING SETS (spec 031), obtido %d", martQueries)
	}

	var resp RelatorioCidadeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if len(resp.Dias) != 1 || resp.Dias[0].TempMaxC == nil || *resp.Dias[0].TempMaxC != 28.47 {
		t.Fatalf("linhas diárias devem preservar valor sem arredondamento: %+v", resp.Dias)
	}
	if len(resp.Subtotais) != 1 || resp.TotalGeral == nil || resp.TotalGeral.CityName != "Total Geral" {
		t.Fatalf("subtotais/total geral inesperados: sub=%+v total=%+v", resp.Subtotais, resp.TotalGeral)
	}
}

func TestRelatorioMensalPartitionFilterAndInvalidMonths(t *testing.T) {
	base := defaultFakeBQ()
	var capturedParams map[string]any
	origFn := base.queryFn
	base.queryFn = func(sql string, params map[string]any, dest any) error {
		if strings.Contains(sql, "@inicio_date") {
			capturedParams = params
		}
		return origFn(sql, params, dest)
	}

	h := setupTestAPI(t, base)

	// Virada de ano: 2025-12 deve gerar fim_date_excl = 2026-01-01 (spec 033)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/api/v1/relatorio-mensal/dados?cidades=Florian%C3%B3polis&inicio=2025-11&fim=2025-12",
		nil,
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
	}
	if capturedParams["inicio_date"] != (civil.Date{Year: 2025, Month: time.November, Day: 1}) {
		t.Fatalf("inicio_date inesperado: %+v", capturedParams["inicio_date"])
	}
	if capturedParams["fim_date_excl"] != (civil.Date{Year: 2026, Month: time.January, Day: 1}) {
		t.Fatalf("fim_date_excl inesperado na virada de ano: %+v", capturedParams["fim_date_excl"])
	}

	// Meses inválidos -> 422 (spec 033 REQ-3)
	for _, invalidURL := range []string{
		"/api/v1/relatorio-mensal/dados?cidades=Florian%C3%B3polis&inicio=2025-13&fim=2025-13",
		"/api/v1/relatorio-mensal/dados?cidades=Florian%C3%B3polis&inicio=2025-00&fim=2025-01",
		"/api/v1/relatorio-mensal/dados?cidades=Florian%C3%B3polis&inicio=0000-01&fim=2025-01",
		"/api/v1/relatorio-mensal/dados?cidades=Florian%C3%B3polis&inicio=2025-01&fim=9999-12",
	} {
		recInv := httptest.NewRecorder()
		h.ServeHTTP(recInv, httptest.NewRequest(http.MethodGet, invalidURL, nil))
		if recInv.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: esperado 422, obtido %d", invalidURL, recInv.Code)
		}
	}
}

func TestCalculationsAndEmptyMart(t *testing.T) {
	// Testa cálculos em Go (spec 026 REQ-4): cidades._resumo, comparativo resumo e desvio dia-vs-historico
	h := setupTestAPI(t, defaultFakeBQ())

	recClima := httptest.NewRecorder()
	h.ServeHTTP(recClima, httptest.NewRequest(http.MethodGet, "/api/v1/cidades/clima?city=Florian%C3%B3polis&days=90", nil))
	var climaResp CidadeClimaResponse
	if err := json.Unmarshal(recClima.Body.Bytes(), &climaResp); err != nil {
		t.Fatal(err)
	}
	if climaResp.Resumo == nil || *climaResp.Resumo.TempMaxMean != 28.0 || climaResp.Resumo.TempAnomalyMean != nil || climaResp.Resumo.DiasChuva != 1 {
		t.Fatalf("resumo de cidades inesperado: %+v", climaResp.Resumo)
	}

	recHist := httptest.NewRecorder()
	h.ServeHTTP(recHist, httptest.NewRequest(http.MethodGet, "/api/v1/comparativo/dia-vs-historico?city=Florian%C3%B3polis&date=2026-09-01", nil))
	var histResp DiaVsHistoricoResponse
	if err := json.Unmarshal(recHist.Body.Bytes(), &histResp); err != nil {
		t.Fatal(err)
	}
	if histResp.Desvio == nil || *histResp.Desvio.Medio != 2.0 {
		t.Fatalf("desvio dia-vs-historico inesperado: %+v", histResp.Desvio)
	}

	// Mart vazio -> respostas vazias válidas (spec 026 REQ-2)
	emptyBQ := &fakeBQ{maxDates: map[string]*string{}, minDates: map[string]*string{}}
	hEmpty := setupTestAPI(t, emptyBQ)
	recEmpty := httptest.NewRecorder()
	hEmpty.ServeHTTP(recEmpty, httptest.NewRequest(http.MethodGet, "/api/v1/temperatura/rankings?days=7", nil))
	if recEmpty.Code != http.StatusOK || !strings.Contains(recEmpty.Body.String(), `"quentes":[]`) {
		t.Fatalf("esperado quentes:[] em mart vazio, obtido %d %s", recEmpty.Code, recEmpty.Body.String())
	}
}
