package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"cloud.google.com/go/bigquery"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
)

const (
	TableDaily  = "open_meteo_daily"
	TableHourly = "open_meteo_hourly"
)

// Store abstrai as operações de escrita no BigQuery para permitir testes sem GCP.
type Store interface {
	EnsureDataset(ctx context.Context) error
	EnsureTable(ctx context.Context, tableName string) error
	DeleteWindow(ctx context.Context, tableName, startDate, endDate string) error
	InsertDaily(ctx context.Context, records []DailyRecord) error
	InsertHourly(ctx context.Context, records []HourlyRecord) error
	Close() error
}

// BQStore implementa Store usando o SDK oficial cloud.google.com/go/bigquery.
type BQStore struct {
	client   *bigquery.Client
	project  string
	dataset  string
	location string
}

// NewBQStore inicializa o cliente BigQuery com a service account do pipeline.
func NewBQStore(ctx context.Context, cfg Config) (*BQStore, error) {
	if cfg.GCPProject == "" {
		return nil, errors.New("GCP_PROJECT_ID não definido")
	}
	if cfg.CredentialsPath == "" {
		return nil, errors.New(
			"GOOGLE_APPLICATION_CREDENTIALS_PIPELINE não definido. Aponte para o JSON da service account do pipeline/dbt",
		)
	}
	client, err := bigquery.NewClient(
		ctx,
		cfg.GCPProject,
		option.WithCredentialsFile(cfg.CredentialsPath),
	)
	if err != nil {
		return nil, fmt.Errorf("erro criando cliente BigQuery: %w", err)
	}
	return &BQStore{
		client:   client,
		project:  cfg.GCPProject,
		dataset:  cfg.BQDataset,
		location: cfg.BQLocation,
	}, nil
}

func (s *BQStore) Close() error {
	if s.client != nil {
		return s.client.Close()
	}
	return nil
}

func (s *BQStore) EnsureDataset(ctx context.Context) error {
	ds := s.client.Dataset(s.dataset)
	err := ds.Create(ctx, &bigquery.DatasetMetadata{
		Location: s.location,
	})
	if err != nil && !isAlreadyExists(err) {
		return fmt.Errorf("erro garantindo dataset %s.%s: %w", s.project, s.dataset, err)
	}
	return nil
}

func (s *BQStore) EnsureTable(ctx context.Context, tableName string) error {
	schema, err := tableSchema(tableName)
	if err != nil {
		return err
	}
	meta := &bigquery.TableMetadata{
		Schema:     schema,
		Clustering: &bigquery.Clustering{Fields: []string{"location_id"}},
	}
	if tableName == TableDaily {
		// Sem expiração: mantém histórico suficiente para janela móvel de 30d e reprocessamentos.
		meta.TimePartitioning = &bigquery.TimePartitioning{
			Type:  bigquery.DayPartitioningType,
			Field: "date",
		}
	} else {
		// open_meteo_hourly expira em ~450 dias; histórico completo vive em mart_climate__hourly_facts.
		meta.TimePartitioning = &bigquery.TimePartitioning{
			Type:       bigquery.DayPartitioningType,
			Field:      "timestamp",
			Expiration: 450 * 24 * time.Hour,
		}
	}

	tbl := s.client.Dataset(s.dataset).Table(tableName)
	if err := tbl.Create(ctx, meta); err != nil && !isAlreadyExists(err) {
		return fmt.Errorf("erro garantindo tabela %s.%s.%s: %w", s.project, s.dataset, tableName, err)
	}
	return nil
}

func (s *BQStore) DeleteWindow(ctx context.Context, tableName, startDate, endDate string) error {
	tableID := fmt.Sprintf("%s.%s.%s", s.project, s.dataset, tableName)

	var dml string
	var params []bigquery.QueryParameter
	if tableName == TableDaily {
		dml = fmt.Sprintf("DELETE FROM `%s` WHERE `date` BETWEEN DATE(@start_date) AND DATE(@end_date)", tableID)
		params = []bigquery.QueryParameter{
			{Name: "start_date", Value: startDate},
			{Name: "end_date", Value: endDate},
		}
	} else {
		dml = fmt.Sprintf(
			"DELETE FROM `%s` WHERE `timestamp` >= TIMESTAMP(@start_ts) AND `timestamp` <= TIMESTAMP(@end_ts)",
			tableID,
		)
		params = []bigquery.QueryParameter{
			{Name: "start_ts", Value: startDate + " 00:00:00"},
			{Name: "end_ts", Value: endDate + " 23:59:59"},
		}
	}

	q := s.client.Query(dml)
	q.Parameters = params
	q.Location = s.location

	job, err := q.Run(ctx)
	if err != nil {
		return fmt.Errorf("erro iniciando DELETE em %s: %w", tableName, err)
	}
	status, err := job.Wait(ctx)
	if err != nil {
		return fmt.Errorf("erro aguardando DELETE em %s: %w", tableName, err)
	}
	if err := status.Err(); err != nil {
		return fmt.Errorf("erro executando DELETE em %s: %w", tableName, err)
	}

	slog.Info("Registros deletados", "table", tableName, "start", startDate, "end", endDate)
	return nil
}

func (s *BQStore) InsertDaily(ctx context.Context, records []DailyRecord) error {
	return s.loadNDJSON(ctx, TableDaily, records)
}

func (s *BQStore) InsertHourly(ctx context.Context, records []HourlyRecord) error {
	return s.loadNDJSON(ctx, TableHourly, records)
}

func (s *BQStore) loadNDJSON(ctx context.Context, tableName string, records any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	var count int

	switch typed := records.(type) {
	case []DailyRecord:
		count = len(typed)
		for _, r := range typed {
			if err := enc.Encode(r); err != nil {
				return fmt.Errorf("erro serializando registro daily: %w", err)
			}
		}
	case []HourlyRecord:
		count = len(typed)
		for _, r := range typed {
			if err := enc.Encode(r); err != nil {
				return fmt.Errorf("erro serializando registro hourly: %w", err)
			}
		}
	default:
		return fmt.Errorf("tipo de registros não suportado para %s", tableName)
	}

	if count == 0 {
		slog.Warn("Nenhum registro para inserir", "table", tableName)
		return nil
	}

	schema, err := tableSchema(tableName)
	if err != nil {
		return err
	}

	src := bigquery.NewReaderSource(&buf)
	src.SourceFormat = bigquery.JSON
	src.Schema = schema

	loader := s.client.Dataset(s.dataset).Table(tableName).LoaderFrom(src)
	loader.WriteDisposition = bigquery.WriteAppend
	loader.Location = s.location

	job, err := loader.Run(ctx)
	if err != nil {
		return fmt.Errorf("erro iniciando load job em %s: %w", tableName, err)
	}
	status, err := job.Wait(ctx)
	if err != nil {
		return fmt.Errorf("erro aguardando load job em %s: %w", tableName, err)
	}
	if err := status.Err(); err != nil {
		return fmt.Errorf("erro no load job de %s: %w", tableName, err)
	}

	slog.Info("Registros inseridos", "table", tableName, "count", count)
	return nil
}

func tableSchema(tableName string) (bigquery.Schema, error) {
	switch tableName {
	case TableDaily:
		return bigquery.Schema{
			{Name: "location_id", Type: bigquery.StringFieldType, Required: true},
			{Name: "date", Type: bigquery.DateFieldType, Required: true},
			{Name: "latitude", Type: bigquery.FloatFieldType},
			{Name: "longitude", Type: bigquery.FloatFieldType},
			{Name: "temperature_2m_max", Type: bigquery.FloatFieldType},
			{Name: "temperature_2m_min", Type: bigquery.FloatFieldType},
			{Name: "precipitation_sum", Type: bigquery.FloatFieldType},
			{Name: "rain_sum", Type: bigquery.FloatFieldType},
			{Name: "wind_speed_10m_max", Type: bigquery.FloatFieldType},
			{Name: "sunrise", Type: bigquery.TimestampFieldType},
			{Name: "sunset", Type: bigquery.TimestampFieldType},
			{Name: "uv_index_max", Type: bigquery.FloatFieldType},
			{Name: "_extracted_at", Type: bigquery.TimestampFieldType},
		}, nil
	case TableHourly:
		return bigquery.Schema{
			{Name: "location_id", Type: bigquery.StringFieldType, Required: true},
			{Name: "timestamp", Type: bigquery.TimestampFieldType, Required: true},
			{Name: "latitude", Type: bigquery.FloatFieldType},
			{Name: "longitude", Type: bigquery.FloatFieldType},
			{Name: "elevation", Type: bigquery.FloatFieldType},
			{Name: "timezone", Type: bigquery.StringFieldType},
			{Name: "temperature_2m", Type: bigquery.FloatFieldType},
			{Name: "relative_humidity_2m", Type: bigquery.IntegerFieldType},
			{Name: "precipitation", Type: bigquery.FloatFieldType},
			{Name: "wind_speed_10m", Type: bigquery.FloatFieldType},
			{Name: "wind_direction_10m", Type: bigquery.IntegerFieldType},
			{Name: "surface_pressure", Type: bigquery.FloatFieldType},
			{Name: "cloud_cover", Type: bigquery.IntegerFieldType},
			{Name: "visibility", Type: bigquery.FloatFieldType},
			{Name: "weather_code", Type: bigquery.IntegerFieldType},
			{Name: "_extracted_at", Type: bigquery.TimestampFieldType},
		}, nil
	default:
		return nil, fmt.Errorf("tabela desconhecida: %s", tableName)
	}
}

func isAlreadyExists(err error) bool {
	var apiErr *googleapi.Error
	if errors.As(err, &apiErr) {
		return apiErr.Code == http.StatusConflict
	}
	return false
}
