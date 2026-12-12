//go:build bqintegration

package bq

import (
	"context"
	"fmt"
	"testing"

	"github.com/jeysel-dev/weather-analytics/api/internal/config"
)

// TestManualDryRunEstimate executa a camada 2 manual da spec 026:
// estima bytes via DryRun respeitando MaxBytesBilled antes de qualquer medição real.
// Uso: go test -tags=bqintegration -v ./internal/bq -run TestManualDryRunEstimate
func TestManualDryRunEstimate(t *testing.T) {
	cfg := config.FromEnv()
	if cfg.GCPProject == "" || cfg.CredentialsPath == "" {
		t.Skip("GCP_PROJECT_ID ou GOOGLE_APPLICATION_CREDENTIALS_API não definidos")
	}
	cl := NewClient(cfg)
	defer cl.Close()

	ctx := context.Background()
	if err := cl.Ready(ctx); err != nil {
		t.Fatalf("Ready falhou: %v", err)
	}

	rawClient, err := cl.getClient(ctx)
	if err != nil {
		t.Fatalf("getClient falhou: %v", err)
	}
	tbl, err := cl.Tbl("mart_climate__daily_facts", false)
	if err != nil {
		t.Fatalf("Tbl falhou: %v", err)
	}

	q := rawClient.Query(fmt.Sprintf("SELECT MAX(date) AS max_date FROM %s", tbl))
	q.DryRun = true
	q.MaxBytesBilled = cfg.MaxBytesBilled
	job, err := q.Run(ctx)
	if err != nil {
		t.Fatalf("DryRun falhou: %v", err)
	}
	stats := job.LastStatus().Statistics
	t.Logf("DryRun OK — TotalBytesProcessed=%d bytes (MaxBytesBilled=%d)", stats.TotalBytesProcessed, cfg.MaxBytesBilled)
}
