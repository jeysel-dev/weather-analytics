package bq

import (
	"math/big"
	"reflect"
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

func TestStructLoaderHandlesNumericRatAndNestedStruct(t *testing.T) {
	type nested struct {
		City  bigquery.NullString  `bigquery:"city_name"`
		Date  bigquery.NullDate    `bigquery:"date"`
		Valor bigquery.NullFloat64 `bigquery:"valor"`
	}
	type row struct {
		Estacao string               `bigquery:"estacao"`
		Media   bigquery.NullFloat64 `bigquery:"temp_max_media"`
		NilVal  bigquery.NullFloat64 `bigquery:"nil_val"`
		Rec     *nested              `bigquery:"maior_temp_max"`
	}

	schema := bigquery.Schema{
		{Name: "estacao", Type: bigquery.StringFieldType},
		{Name: "temp_max_media", Type: bigquery.NumericFieldType},
		{Name: "nil_val", Type: bigquery.NumericFieldType},
		{
			Name: "maior_temp_max",
			Type: bigquery.RecordFieldType,
			Schema: bigquery.Schema{
				{Name: "city_name", Type: bigquery.StringFieldType},
				{Name: "date", Type: bigquery.DateFieldType},
				{Name: "valor", Type: bigquery.NumericFieldType},
			},
		},
	}

	d := civil.Date{Year: 2026, Month: 12, Day: 12}
	values := []bigquery.Value{
		"Verão",
		big.NewRat(291, 10),
		nil,
		[]bigquery.Value{"Joinville", d, big.NewRat(384, 10)},
	}

	var got row
	loader := &structLoader{target: reflect.ValueOf(&got).Elem()}
	if err := loader.Load(values, schema); err != nil {
		t.Fatalf("Load falhou: %v", err)
	}
	if got.Estacao != "Verão" || !got.Media.Valid || got.Media.Float64 != 29.1 {
		t.Fatalf("campos raiz inesperados: %+v", got)
	}
	if got.NilVal.Valid {
		t.Fatalf("esperado NilVal inválido, obtido %+v", got.NilVal)
	}
	if got.Rec == nil || got.Rec.City.StringVal != "Joinville" || got.Rec.Valor.Float64 != 38.4 || got.Rec.Date.Date != d {
		t.Fatalf("struct aninhado inesperado: %+v", got.Rec)
	}
}
