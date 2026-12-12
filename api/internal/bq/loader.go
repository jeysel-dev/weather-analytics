package bq

import (
	"fmt"
	"math/big"
	"reflect"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
)

// structLoader implementa bigquery.ValueLoader para mapear colunas do BigQuery
// em structs com tags `bigquery:"..."`, convertendo automaticamente NUMERIC/BIGNUMERIC
// (*big.Rat) e INT64 para bigquery.NullFloat64 / float64 — inclusive dentro de STRUCTs.
type structLoader struct {
	target reflect.Value // struct endereçável
}

func (l *structLoader) Load(values []bigquery.Value, schema bigquery.Schema) error {
	return loadStruct(l.target, values, schema)
}

func loadStruct(target reflect.Value, values []bigquery.Value, schema bigquery.Schema) error {
	t := target.Type()
	fieldByTag := make(map[string]int, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("bigquery")
		if tag == "" || tag == "-" {
			continue
		}
		fieldByTag[tag] = i
	}

	for i, fs := range schema {
		idx, ok := fieldByTag[fs.Name]
		if !ok || i >= len(values) {
			continue
		}
		if err := assignValue(target.Field(idx), values[i], fs); err != nil {
			return fmt.Errorf("campo %q: %w", fs.Name, err)
		}
	}
	return nil
}

func assignValue(dst reflect.Value, raw bigquery.Value, fs *bigquery.FieldSchema) error {
	if raw == nil {
		dst.Set(reflect.Zero(dst.Type()))
		return nil
	}

	// Struct aninhado via ponteiro (ex.: MAX_BY(STRUCT(...))).
	if dst.Kind() == reflect.Ptr && dst.Type().Elem().Kind() == reflect.Struct {
		nestedVals, ok := raw.([]bigquery.Value)
		if !ok {
			return fmt.Errorf("esperado []bigquery.Value para STRUCT, obtido %T", raw)
		}
		elem := reflect.New(dst.Type().Elem())
		if err := loadStruct(elem.Elem(), nestedVals, fs.Schema); err != nil {
			return err
		}
		dst.Set(elem)
		return nil
	}

	switch dst.Interface().(type) {
	case bigquery.NullFloat64:
		f, err := toFloat64(raw)
		if err != nil {
			return err
		}
		dst.Set(reflect.ValueOf(bigquery.NullFloat64{Float64: f, Valid: true}))
		return nil

	case bigquery.NullInt64:
		n, err := toInt64(raw)
		if err != nil {
			return err
		}
		dst.Set(reflect.ValueOf(bigquery.NullInt64{Int64: n, Valid: true}))
		return nil

	case bigquery.NullString:
		s, ok := raw.(string)
		if !ok {
			return fmt.Errorf("esperado string, obtido %T", raw)
		}
		dst.Set(reflect.ValueOf(bigquery.NullString{StringVal: s, Valid: true}))
		return nil

	case bigquery.NullDate:
		d, ok := raw.(civil.Date)
		if !ok {
			return fmt.Errorf("esperado civil.Date, obtido %T", raw)
		}
		dst.Set(reflect.ValueOf(bigquery.NullDate{Date: d, Valid: true}))
		return nil

	case bigquery.NullTimestamp:
		ts, ok := raw.(time.Time)
		if !ok {
			return fmt.Errorf("esperado time.Time, obtido %T", raw)
		}
		dst.Set(reflect.ValueOf(bigquery.NullTimestamp{Timestamp: ts, Valid: true}))
		return nil

	case time.Time:
		ts, ok := raw.(time.Time)
		if !ok {
			return fmt.Errorf("esperado time.Time, obtido %T", raw)
		}
		dst.Set(reflect.ValueOf(ts))
		return nil
	}

	switch dst.Kind() {
	case reflect.String:
		s, ok := raw.(string)
		if !ok {
			return fmt.Errorf("esperado string, obtido %T", raw)
		}
		dst.SetString(s)
		return nil
	case reflect.Int64:
		n, err := toInt64(raw)
		if err != nil {
			return err
		}
		dst.SetInt(n)
		return nil
	case reflect.Float64:
		f, err := toFloat64(raw)
		if err != nil {
			return err
		}
		dst.SetFloat(f)
		return nil
	default:
		return fmt.Errorf("tipo de destino não suportado: %s (valor %T)", dst.Type(), raw)
	}
}

func toFloat64(raw bigquery.Value) (float64, error) {
	switch v := raw.(type) {
	case float64:
		return v, nil
	case *big.Rat:
		f, _ := v.Float64()
		return f, nil
	case int64:
		return float64(v), nil
	default:
		return 0, fmt.Errorf("não conversível para float64: %T", raw)
	}
}

func toInt64(raw bigquery.Value) (int64, error) {
	switch v := raw.(type) {
	case int64:
		return v, nil
	case *big.Rat:
		if v.IsInt() {
			return v.Num().Int64(), nil
		}
		f, _ := v.Float64()
		return int64(f), nil
	default:
		return 0, fmt.Errorf("não conversível para int64: %T", raw)
	}
}
