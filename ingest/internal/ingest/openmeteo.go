package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ForecastPayload espelha o JSON devolvido pela Open-Meteo API para uma localidade.
type ForecastPayload struct {
	Latitude  *float64       `json:"latitude"`
	Longitude *float64       `json:"longitude"`
	Elevation *float64       `json:"elevation"`
	Timezone  *string        `json:"timezone"`
	Daily     DailyPayload   `json:"daily"`
	Hourly    HourlyPayload  `json:"hourly"`
}

type DailyPayload struct {
	Time             []string   `json:"time"`
	Temperature2mMax []*float64 `json:"temperature_2m_max"`
	Temperature2mMin []*float64 `json:"temperature_2m_min"`
	PrecipitationSum []*float64 `json:"precipitation_sum"`
	RainSum          []*float64 `json:"rain_sum"`
	WindSpeed10mMax  []*float64 `json:"wind_speed_10m_max"`
	Sunrise          []*string  `json:"sunrise"`
	Sunset           []*string  `json:"sunset"`
	UVIndexMax       []*float64 `json:"uv_index_max"`
}

type HourlyPayload struct {
	Time               []string   `json:"time"`
	Temperature2m      []*float64 `json:"temperature_2m"`
	RelativeHumidity2m []*int64   `json:"relative_humidity_2m"`
	Precipitation      []*float64 `json:"precipitation"`
	WindSpeed10m       []*float64 `json:"wind_speed_10m"`
	WindDirection10m   []*int64   `json:"wind_direction_10m"`
	SurfacePressure    []*float64 `json:"surface_pressure"`
	CloudCover         []*int64   `json:"cloud_cover"`
	Visibility         []*float64 `json:"visibility"`
	WeatherCode        []*int64   `json:"weather_code"`
}

// Fetcher abstrai a busca em lote na API Open-Meteo para facilitar testes.
type Fetcher interface {
	FetchForecastBatch(ctx context.Context, batch []Location, startDate, endDate string) ([]ForecastPayload, error)
}

// OpenMeteoClient realiza chamadas HTTP com keep-alive e retry exponencial.
type OpenMeteoClient struct {
	BaseURL        string
	HTTPClient     *http.Client
	MaxRetries     int
	RetryBaseDelay time.Duration
}

// NewOpenMeteoClient instancia o cliente HTTP configurado.
func NewOpenMeteoClient(cfg Config) *OpenMeteoClient {
	timeout := cfg.APITimeout
	if timeout <= 0 {
		timeout = DefaultAPITimeout
	}
	baseURL := strings.TrimRight(cfg.APIBase, "/")
	if baseURL == "" {
		baseURL = DefaultAPIBase
	}
	maxRetries := cfg.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}
	baseDelay := cfg.RetryBaseDelay
	if baseDelay <= 0 {
		baseDelay = 1500 * time.Millisecond
	}
	return &OpenMeteoClient{
		BaseURL:        baseURL,
		HTTPClient:     &http.Client{Timeout: timeout},
		MaxRetries:     maxRetries,
		RetryBaseDelay: baseDelay,
	}
}

// FetchForecastBatch busca previsão/histórico recente para um lote de municípios.
// Normaliza resposta de objeto único (1 coordenada) ou array (2+ coordenadas)
// e valida que o número de itens corresponde exatamente ao tamanho do lote.
func (c *OpenMeteoClient) FetchForecastBatch(
	ctx context.Context,
	batch []Location,
	startDate, endDate string,
) ([]ForecastPayload, error) {
	if len(batch) == 0 {
		return nil, nil
	}

	lats := make([]string, len(batch))
	lons := make([]string, len(batch))
	for i, loc := range batch {
		lats[i] = strconv.FormatFloat(loc.Lat, 'f', -1, 64)
		lons[i] = strconv.FormatFloat(loc.Lon, 'f', -1, 64)
	}

	params := url.Values{}
	params.Set("latitude", strings.Join(lats, ","))
	params.Set("longitude", strings.Join(lons, ","))
	params.Set("hourly", HourlyVars)
	params.Set("daily", DailyVars)
	params.Set("timezone", "America/Sao_Paulo")
	params.Set("start_date", startDate)
	params.Set("end_date", endDate)

	endpoint := fmt.Sprintf("%s/forecast?%s", c.BaseURL, params.Encode())

	var lastErr error
	for attempt := 0; attempt <= c.MaxRetries; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}

		resp, err := c.HTTPClient.Do(req)
		if err != nil {
			lastErr = err
			if attempt < c.MaxRetries {
				if waitErr := sleepWithContext(ctx, c.backoff(attempt, "")); waitErr != nil {
					return nil, waitErr
				}
				continue
			}
			return nil, lastErr
		}

		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()

		if readErr != nil {
			lastErr = readErr
			if attempt < c.MaxRetries {
				if waitErr := sleepWithContext(ctx, c.backoff(attempt, "")); waitErr != nil {
					return nil, waitErr
				}
				continue
			}
			return nil, lastErr
		}

		if isRetryableStatus(resp.StatusCode) {
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			if attempt < c.MaxRetries {
				if waitErr := sleepWithContext(ctx, c.backoff(attempt, resp.Header.Get("Retry-After"))); waitErr != nil {
					return nil, waitErr
				}
				continue
			}
			return nil, lastErr
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}

		items, err := decodeForecastBody(body)
		if err != nil {
			return nil, err
		}
		if len(items) != len(batch) {
			return nil, fmt.Errorf(
				"resposta Open-Meteo retornou %d itens para lote de %d municípios",
				len(items),
				len(batch),
			)
		}
		return items, nil
	}

	return nil, lastErr
}

func decodeForecastBody(body []byte) ([]ForecastPayload, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("resposta vazia da Open-Meteo")
	}
	if trimmed[0] == '[' {
		var items []ForecastPayload
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, fmt.Errorf("erro decodificando array Open-Meteo: %w", err)
		}
		return items, nil
	}
	var single ForecastPayload
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return nil, fmt.Errorf("erro decodificando objeto Open-Meteo: %w", err)
	}
	return []ForecastPayload{single}, nil
}

func isRetryableStatus(code int) bool {
	switch code {
	case http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func (c *OpenMeteoClient) backoff(attempt int, retryAfter string) time.Duration {
	if retryAfter != "" {
		if secs, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
	}
	mult := math.Pow(2, float64(attempt))
	return time.Duration(float64(c.RetryBaseDelay) * mult)
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
