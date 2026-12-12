package ingest

import (
	"os"
	"strconv"
	"time"
)

const (
	DefaultAPIBase        = "https://api.open-meteo.com/v1"
	DefaultAPITimeout     = 30 * time.Second
	DefaultBatchSize      = 50
	DefaultMaxFailureRate = 0.10
	DefaultBQDataset      = "weather_raw"
	DefaultBQLocation     = "southamerica-east1"
	DefaultConcurrency    = 4
	DefaultMaxRetries     = 3
)

const (
	HourlyVars = "temperature_2m,relative_humidity_2m,precipitation," +
		"wind_speed_10m,wind_direction_10m,surface_pressure," +
		"cloud_cover,visibility,weather_code"

	DailyVars = "temperature_2m_max,temperature_2m_min,precipitation_sum," +
		"rain_sum,wind_speed_10m_max,sunrise,sunset,uv_index_max"
)

// Config concentra toda a configuração operacional do CLI de ingestão.
type Config struct {
	APIBase         string
	APITimeout      time.Duration
	BatchSize       int
	MaxFailureRate  float64
	Concurrency     int
	MaxRetries      int
	RetryBaseDelay  time.Duration
	GCPProject      string
	BQDataset       string
	BQLocation      string
	CredentialsPath string
	LocationsCSV    string
}

// ConfigFromEnv lê a configuração das variáveis de ambiente com os mesmos
// nomes e defaults históricos do pipeline.
func ConfigFromEnv() Config {
	return Config{
		APIBase:         envOr("OPEN_METEO_API_BASE", DefaultAPIBase),
		APITimeout:      DefaultAPITimeout,
		BatchSize:       envIntOr("OPEN_METEO_BATCH_SIZE", DefaultBatchSize),
		MaxFailureRate:  envFloatOr("INGEST_MAX_FAILURE_RATE", DefaultMaxFailureRate),
		Concurrency:     envIntOr("OPEN_METEO_CONCURRENCY", DefaultConcurrency),
		MaxRetries:      DefaultMaxRetries,
		RetryBaseDelay:  1500 * time.Millisecond,
		GCPProject:      os.Getenv("GCP_PROJECT_ID"),
		BQDataset:       envOr("BIGQUERY_RAW_DATASET", DefaultBQDataset),
		BQLocation:      envOr("BIGQUERY_LOCATION", DefaultBQLocation),
		CredentialsPath: os.Getenv("GOOGLE_APPLICATION_CREDENTIALS_PIPELINE"),
		LocationsCSV:    os.Getenv("LOCATIONS_CSV"),
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envIntOr(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return parsed
}

func envFloatOr(key string, fallback float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return parsed
}
