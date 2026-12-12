package ingest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// StoreFactory cria o Store somente após a coleta ser validada abaixo do limite de falhas.
type StoreFactory func(ctx context.Context, cfg Config) (Store, error)

// Summary resume o resultado de uma execução de ingestão.
type Summary struct {
	DailyCount   int
	HourlyCount  int
	FailedCount  int
	TotalCount   int
	FailureRate  float64
}

// Run executa a coleta concorrente na Open-Meteo, valida a taxa de falhas e,
// somente se válida, substitui a janela [startDate, endDate] no BigQuery.
func Run(
	ctx context.Context,
	cfg Config,
	startDate, endDate string,
	locations []Location,
	fetcher Fetcher,
	storeFactory StoreFactory,
) (Summary, error) {
	if cfg.GCPProject == "" {
		return Summary{}, errors.New("GCP_PROJECT_ID não definido")
	}
	if len(locations) == 0 {
		return Summary{}, errors.New("nenhum município carregado para ingestão")
	}

	extractedAt := time.Now().UTC().Format(time.RFC3339)
	batches := ChunkLocations(locations, cfg.BatchSize)
	concurrency := cfg.Concurrency
	if concurrency < 1 {
		concurrency = 1
	}

	slog.Info(
		"Iniciando coleta Open-Meteo",
		"start", startDate,
		"end", endDate,
		"locations", len(locations),
		"batches", len(batches),
		"batch_size", cfg.BatchSize,
		"concurrency", concurrency,
	)

	type batchResult struct {
		daily  []DailyRecord
		hourly []HourlyRecord
		failed int
	}

	results := make([]batchResult, len(batches))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup

	for idx, batch := range batches {
		wg.Add(1)
		go func(i int, b []Location) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			payloads, err := fetcher.FetchForecastBatch(ctx, b, startDate, endDate)
			if err != nil {
				slog.Error("Falha no lote", "batch", i+1, "total_batches", len(batches), "error", err)
				results[i] = batchResult{failed: len(b)}
				return
			}

			var daily []DailyRecord
			var hourly []HourlyRecord
			for j, loc := range b {
				raw := payloads[j]
				daily = append(daily, FlattenDaily(raw, loc.ID, extractedAt)...)
				hourly = append(hourly, FlattenHourly(raw, loc.ID, extractedAt)...)
			}
			slog.Info("Lote concluído", "batch", i+1, "total_batches", len(batches), "locations", len(b))
			results[i] = batchResult{daily: daily, hourly: hourly}
		}(idx, batch)
	}
	wg.Wait()

	var allDaily []DailyRecord
	var allHourly []HourlyRecord
	var failed int
	for _, r := range results {
		allDaily = append(allDaily, r.daily...)
		allHourly = append(allHourly, r.hourly...)
		failed += r.failed
	}

	failureRate := float64(failed) / float64(len(locations))
	summary := Summary{
		DailyCount:  len(allDaily),
		HourlyCount: len(allHourly),
		FailedCount: failed,
		TotalCount:  len(locations),
		FailureRate: failureRate,
	}

	if len(allDaily) == 0 || failureRate > cfg.MaxFailureRate {
		return summary, fmt.Errorf(
			"coleta abortada ANTES de alterar o BigQuery: erros=%d/%d (%.1f%%), limite=%.1f%%, daily=%d",
			failed,
			len(locations),
			failureRate*100,
			cfg.MaxFailureRate*100,
			len(allDaily),
		)
	}

	store, err := storeFactory(ctx, cfg)
	if err != nil {
		return summary, err
	}
	defer store.Close()

	slog.Info("Preparando dataset BigQuery", "project", cfg.GCPProject, "dataset", cfg.BQDataset)
	if err := store.EnsureDataset(ctx); err != nil {
		return summary, err
	}
	if err := store.EnsureTable(ctx, TableDaily); err != nil {
		return summary, err
	}
	if err := store.EnsureTable(ctx, TableHourly); err != nil {
		return summary, err
	}

	// Só substitui a janela no BigQuery após coleta validada (evita perda de dados).
	if err := store.DeleteWindow(ctx, TableDaily, startDate, endDate); err != nil {
		return summary, err
	}
	if err := store.DeleteWindow(ctx, TableHourly, startDate, endDate); err != nil {
		return summary, err
	}

	if err := store.InsertDaily(ctx, allDaily); err != nil {
		return summary, err
	}
	if err := store.InsertHourly(ctx, allHourly); err != nil {
		return summary, err
	}

	slog.Info(
		"Ingestão concluída",
		"daily", summary.DailyCount,
		"hourly", summary.HourlyCount,
		"errors", fmt.Sprintf("%d/%d", summary.FailedCount, summary.TotalCount),
	)
	return summary, nil
}
