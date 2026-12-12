package bq

import (
	"testing"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"

	"github.com/jeysel-dev/weather-analytics/api/internal/config"
)

func TestTblQualifiesDatasetAndSeeds(t *testing.T) {
	cl := NewClient(config.Config{
		GCPProject:     "proj-test",
		BQDataset:      "marts",
		BQSeedsDataset: "seeds",
	})
	got, err := cl.Tbl("mart_climate__daily_facts", false)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if got != "`proj-test.marts.mart_climate__daily_facts`" {
		t.Fatalf("esperado `proj-test.marts.mart_climate__daily_facts`, obtido %s", got)
	}

	gotSeed, err := cl.Tbl("locations", true)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if gotSeed != "`proj-test.seeds.locations`" {
		t.Fatalf("esperado `proj-test.seeds.locations`, obtido %s", gotSeed)
	}
}

func TestTblRequiresProject(t *testing.T) {
	cl := NewClient(config.Config{BQDataset: "marts"})
	if _, err := cl.Tbl("x", false); err == nil {
		t.Fatal("esperado erro quando GCP_PROJECT_ID está vazio")
	}
}

func TestNullHelpers(t *testing.T) {
	if p := NullFloatPtr(bigquery.NullFloat64{Valid: false}); p != nil {
		t.Fatalf("esperado nil, obtido %v", *p)
	}
	if p := NullFloatPtr(bigquery.NullFloat64{Float64: 23.5, Valid: true}); p == nil || *p != 23.5 {
		t.Fatalf("esperado 23.5, obtido %v", p)
	}
	if p := NullDatePtr(bigquery.NullDate{Date: civil.Date{Year: 2026, Month: 9, Day: 1}, Valid: true}); p == nil || *p != "2026-09-01" {
		t.Fatalf("esperado 2026-09-01, obtido %v", p)
	}
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	if p := NullTimePtr(bigquery.NullTimestamp{Timestamp: now, Valid: true}); p == nil || !p.Equal(now) {
		t.Fatalf("esperado %v, obtido %v", now, p)
	}
}
