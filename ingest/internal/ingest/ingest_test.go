package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func f64(v float64) *float64 { return &v }
func i64(v int64) *int64     { return &v }
func strPtr(v string) *string { return &v }

func TestChunkLocationsSplitsEvenlyAndRemainder(t *testing.T) {
	locs := make([]Location, 5)
	for i := range locs {
		locs[i] = Location{ID: "c", Lat: -27.0, Lon: -49.0}
	}
	chunks := ChunkLocations(locs, 2)
	if len(chunks) != 3 {
		t.Fatalf("esperado 3 lotes, obtido %d", len(chunks))
	}
	gotLens := []int{len(chunks[0]), len(chunks[1]), len(chunks[2])}
	wantLens := []int{2, 2, 1}
	for i := range wantLens {
		if gotLens[i] != wantLens[i] {
			t.Fatalf("lote %d: esperado %d, obtido %d", i, wantLens[i], gotLens[i])
		}
	}
}

func TestNormTSAddsSecondsAndReplacesT(t *testing.T) {
	if got := NormTS(strPtr("2026-09-01T14:30")); got == nil || *got != "2026-09-01 14:30:00" {
		t.Fatalf("esperado 2026-09-01 14:30:00, obtido %v", got)
	}
	if got := NormTS(strPtr("2026-09-01T14:30:15")); got == nil || *got != "2026-09-01 14:30:15" {
		t.Fatalf("esperado 2026-09-01 14:30:15, obtido %v", got)
	}
	if got := NormTS(nil); got != nil {
		t.Fatalf("esperado nil, obtido %v", *got)
	}
}

func TestFetchForecastBatchNormalizesSingleObjectResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"latitude":-27.6,"daily":{"time":["2026-09-01"]}}`))
	}))
	defer srv.Close()

	client := NewOpenMeteoClient(Config{
		APIBase:        srv.URL,
		APITimeout:     5 * time.Second,
		MaxRetries:     1,
		RetryBaseDelay: 5 * time.Millisecond,
	})

	batch := []Location{{ID: "florianopolis", Lat: -27.6, Lon: -48.5}}
	items, err := client.FetchForecastBatch(context.Background(), batch, "2026-09-01", "2026-09-01")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("esperado 1 item, obtido %d", len(items))
	}
	if items[0].Latitude == nil || *items[0].Latitude != -27.6 {
		t.Fatalf("latitude esperada -27.6, obtida %v", items[0].Latitude)
	}
}

func TestFetchForecastBatchErrorsOnLengthMismatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"latitude":-27.6}]`))
	}))
	defer srv.Close()

	client := NewOpenMeteoClient(Config{
		APIBase:        srv.URL,
		APITimeout:     5 * time.Second,
		MaxRetries:     0,
		RetryBaseDelay: 5 * time.Millisecond,
	})

	batch := []Location{
		{ID: "florianopolis", Lat: -27.6, Lon: -48.5},
		{ID: "joinville", Lat: -26.3, Lon: -48.8},
	}
	_, err := client.FetchForecastBatch(context.Background(), batch, "2026-09-01", "2026-09-01")
	if err == nil || !strings.Contains(err.Error(), "retornou 1 itens para lote de 2") {
		t.Fatalf("esperado erro de divergência de tamanho, obtido: %v", err)
	}
}

func TestFetchForecastBatchRetriesTransientStatus(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"latitude":-27.6,"daily":{"time":["2026-09-01"]}}`))
	}))
	defer srv.Close()

	client := NewOpenMeteoClient(Config{
		APIBase:        srv.URL,
		APITimeout:     5 * time.Second,
		MaxRetries:     3,
		RetryBaseDelay: 5 * time.Millisecond,
	})

	batch := []Location{{ID: "florianopolis", Lat: -27.6, Lon: -48.5}}
	items, err := client.FetchForecastBatch(context.Background(), batch, "2026-09-01", "2026-09-01")
	if err != nil {
		t.Fatalf("esperado sucesso após retry, obtido: %v", err)
	}
	if len(items) != 1 || attempts.Load() != 3 {
		t.Fatalf("esperado 3 tentativas e 1 item, obtido attempts=%d len=%d", attempts.Load(), len(items))
	}
}

func TestFlattenDailyAndHourlyRecords(t *testing.T) {
	raw := ForecastPayload{
		Latitude:  f64(-27.6),
		Longitude: f64(-48.5),
		Elevation: f64(10.0),
		Timezone:  strPtr("America/Sao_Paulo"),
		Daily: DailyPayload{
			Time:             []string{"2026-09-01"},
			Temperature2mMax: []*float64{f64(28.5)},
			Temperature2mMin: []*float64{f64(16.2)},
			PrecipitationSum: []*float64{f64(12.4)},
			RainSum:          []*float64{f64(12.4)},
			WindSpeed10mMax:  []*float64{f64(34.0)},
			Sunrise:          []*string{strPtr("2026-09-01T06:25")},
			Sunset:           []*string{strPtr("2026-09-01T18:05")},
			UVIndexMax:       []*float64{f64(7.5)},
		},
		Hourly: HourlyPayload{
			Time:               []string{"2026-09-01T00:00"},
			Temperature2m:      []*float64{f64(18.0)},
			RelativeHumidity2m: []*int64{i64(82)},
			Precipitation:      []*float64{f64(0.0)},
			WindSpeed10m:       []*float64{f64(10.5)},
			WindDirection10m:   []*int64{i64(180)},
			SurfacePressure:    []*float64{f64(1015.2)},
			CloudCover:         []*int64{i64(40)},
			Visibility:         []*float64{f64(10000.0)},
			WeatherCode:        []*int64{i64(2)},
		},
	}

	daily := FlattenDaily(raw, "florianopolis", "2026-09-02T00:00:00Z")
	hourly := FlattenHourly(raw, "florianopolis", "2026-09-02T00:00:00Z")

	if len(daily) != 1 {
		t.Fatalf("esperado 1 daily, obtido %d", len(daily))
	}
	if daily[0].LocationID != "florianopolis" || daily[0].Sunrise == nil || *daily[0].Sunrise != "2026-09-01 06:25:00" {
		t.Fatalf("daily inválido: %+v", daily[0])
	}

	if len(hourly) != 1 {
		t.Fatalf("esperado 1 hourly, obtido %d", len(hourly))
	}
	if hourly[0].Timestamp != "2026-09-01 00:00:00" || hourly[0].WeatherCode == nil || *hourly[0].WeatherCode != 2 {
		t.Fatalf("hourly inválido: %+v", hourly[0])
	}

	// Garante que NDJSON serializa corretamente.
	b, err := json.Marshal(daily[0])
	if err != nil || !strings.Contains(string(b), `"sunrise":"2026-09-01 06:25:00"`) {
		t.Fatalf("serialização daily inesperada: %s err=%v", string(b), err)
	}
}

type fakeFetcher struct {
	fn func(ctx context.Context, batch []Location, startDate, endDate string) ([]ForecastPayload, error)
}

func (f *fakeFetcher) FetchForecastBatch(ctx context.Context, batch []Location, startDate, endDate string) ([]ForecastPayload, error) {
	return f.fn(ctx, batch, startDate, endDate)
}

type fakeStore struct {
	mu            sync.Mutex
	ensureDSCalls int
	ensureTbls    []string
	deletedTbls   []string
	insertedDaily int
	insertedHrly  int
}

func (s *fakeStore) EnsureDataset(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureDSCalls++
	return nil
}

func (s *fakeStore) EnsureTable(ctx context.Context, tableName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureTbls = append(s.ensureTbls, tableName)
	return nil
}

func (s *fakeStore) DeleteWindow(ctx context.Context, tableName, startDate, endDate string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletedTbls = append(s.deletedTbls, tableName)
	return nil
}

func (s *fakeStore) InsertDaily(ctx context.Context, records []DailyRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.insertedDaily += len(records)
	return nil
}

func (s *fakeStore) InsertHourly(ctx context.Context, records []HourlyRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.insertedHrly += len(records)
	return nil
}

func (s *fakeStore) Close() error { return nil }

func TestRunAbortsBeforeTouchingBigQueryWhenFetchFails(t *testing.T) {
	locs := []Location{{ID: "florianopolis", Lat: -27.6, Lon: -48.5}}
	cfg := Config{
		GCPProject:     "test-project",
		BQDataset:      "weather_raw",
		BatchSize:      50,
		MaxFailureRate: 0.10,
		Concurrency:    2,
	}

	fetcher := &fakeFetcher{
		fn: func(ctx context.Context, batch []Location, startDate, endDate string) ([]ForecastPayload, error) {
			return nil, errors.New("API down")
		},
	}

	storeCreated := false
	storeFactory := func(ctx context.Context, c Config) (Store, error) {
		storeCreated = true
		return &fakeStore{}, nil
	}

	_, err := Run(context.Background(), cfg, "2026-09-01", "2026-09-02", locs, fetcher, storeFactory)
	if err == nil {
		t.Fatal("esperado erro ao falhar coleta")
	}
	if storeCreated {
		t.Fatal("store BigQuery não deveria ter sido inicializado quando a coleta falhou")
	}
}

func TestRunConcurrentSuccessWritesToStore(t *testing.T) {
	locs := []Location{
		{ID: "florianopolis", Lat: -27.6, Lon: -48.5},
		{ID: "joinville", Lat: -26.3, Lon: -48.8},
		{ID: "blumenau", Lat: -26.9, Lon: -49.0},
	}
	cfg := Config{
		GCPProject:     "test-project",
		BQDataset:      "weather_raw",
		BatchSize:      1,
		MaxFailureRate: 0.10,
		Concurrency:    3,
	}

	fetcher := &fakeFetcher{
		fn: func(ctx context.Context, batch []Location, startDate, endDate string) ([]ForecastPayload, error) {
			out := make([]ForecastPayload, len(batch))
			for i := range batch {
				out[i] = ForecastPayload{
					Latitude: f64(batch[i].Lat),
					Daily:    DailyPayload{Time: []string{"2026-09-01"}},
					Hourly:   HourlyPayload{Time: []string{"2026-09-01T00:00", "2026-09-01T01:00"}},
				}
			}
			return out, nil
		},
	}

	store := &fakeStore{}
	storeFactory := func(ctx context.Context, c Config) (Store, error) {
		return store, nil
	}

	summary, err := Run(context.Background(), cfg, "2026-09-01", "2026-09-01", locs, fetcher, storeFactory)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if summary.DailyCount != 3 || summary.HourlyCount != 6 || summary.FailedCount != 0 {
		t.Fatalf("resumo inesperado: %+v", summary)
	}
	if store.ensureDSCalls != 1 || len(store.deletedTbls) != 2 || store.insertedDaily != 3 || store.insertedHrly != 6 {
		t.Fatalf("chamadas no store inesperadas: %+v", store)
	}
}

func TestLoadLocationsFromTempCSV(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "locations.csv")
	content := "location_id,name,latitude,longitude\nflorianopolis,Florianópolis,-27.59,-48.54\n"
	if err := os.WriteFile(csvPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	locs, used, err := LoadLocations(csvPath)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if used != csvPath || len(locs) != 1 || locs[0].ID != "florianopolis" {
		t.Fatalf("resultado inesperado: locs=%+v used=%s", locs, used)
	}
}
