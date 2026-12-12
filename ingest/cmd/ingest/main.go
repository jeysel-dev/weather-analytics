package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"time"

	"github.com/jeysel-dev/weather-analytics/ingest/internal/ingest"
)

func main() {
	days := flag.Int("days", 2, "Janela de coleta em dias (padrão: 2)")
	startFlag := flag.String("start", "", "Data inicial backfill: YYYY-MM-DD")
	endFlag := flag.String("end", "", "Data final backfill: YYYY-MM-DD")
	flag.Parse()

	cfg := ingest.ConfigFromEnv()

	startDate := *startFlag
	endDate := *endFlag
	if startDate == "" || endDate == "" {
		today := time.Now()
		endDate = today.Format("2006-01-02")
		startDate = today.AddDate(0, 0, -*days).Format("2006-01-02")
	}

	locations, _, err := ingest.LoadLocations(cfg.LocationsCSV)
	if err != nil {
		slog.Error("Erro carregando localidades", "error", err)
		os.Exit(1)
	}

	fetcher := ingest.NewOpenMeteoClient(cfg)
	storeFactory := func(ctx context.Context, c ingest.Config) (ingest.Store, error) {
		return ingest.NewBQStore(ctx, c)
	}

	if _, err := ingest.Run(context.Background(), cfg, startDate, endDate, locations, fetcher, storeFactory); err != nil {
		slog.Error("Falha na ingestão", "error", err)
		os.Exit(1)
	}
}
