package bq

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"sync"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"

	"github.com/jeysel-dev/weather-analytics/api/internal/config"
)

// QueryRunner abstrai o acesso ao BigQuery para permitir testes determinísticos sem GCP.
type QueryRunner interface {
	Tbl(name string, seeds bool) (string, error)
	QueryInto(ctx context.Context, sql string, params map[string]any, dest any) error
	MaxDate(ctx context.Context, table string) (*string, error)
	MinDate(ctx context.Context, table string) (*string, error)
	Ready(ctx context.Context) error
	Close() error
}

const (
	ReadySuccessTTL = 60 * time.Second
	ReadyFailureTTL = 15 * time.Second
	ReadyTimeout    = 3 * time.Second
)

type readyFlight struct {
	done chan struct{}
	err  error
}

type cacheEntry struct {
	expiresAt time.Time
	value     *string
}

// Client encapsula o *bigquery.Client (inicialização lazy/singleton thread-safe),
// MaxBytesBilled explícito e cache TTL em memória para metadados de data e readiness.
type Client struct {
	cfg config.Config

	initMu sync.Mutex
	client *bigquery.Client

	metaMu    sync.RWMutex
	metaCache map[string]cacheEntry
	nowFunc   func() time.Time

	readyMu      sync.Mutex
	readyExpires time.Time
	readyErr     error
	readyInFl    *readyFlight
	readyProbeFn func(ctx context.Context) error
}

// NewClient cria o wrapper de BigQuery sem abrir conexão imediata (permite boot
// de /health e testes sem credenciais GCP).
func NewClient(cfg config.Config) *Client {
	return &Client{
		cfg:       cfg,
		metaCache: make(map[string]cacheEntry),
		nowFunc:   time.Now,
	}
}

func (c *Client) getClient(ctx context.Context) (*bigquery.Client, error) {
	c.initMu.Lock()
	defer c.initMu.Unlock()

	if c.client != nil {
		return c.client, nil
	}
	if c.cfg.GCPProject == "" {
		return nil, errors.New("GCP_PROJECT_ID não definido")
	}
	if c.cfg.CredentialsPath == "" {
		return nil, errors.New("GOOGLE_APPLICATION_CREDENTIALS_API não definido")
	}

	cl, err := bigquery.NewClient(
		ctx,
		c.cfg.GCPProject,
		option.WithCredentialsFile(c.cfg.CredentialsPath),
	)
	if err != nil {
		return nil, fmt.Errorf("erro criando cliente BigQuery: %w", err)
	}
	if c.cfg.BQLocation != "" {
		cl.Location = c.cfg.BQLocation
	}
	c.client = cl
	return c.client, nil
}

func (c *Client) Close() error {
	c.initMu.Lock()
	defer c.initMu.Unlock()
	if c.client != nil {
		err := c.client.Close()
		c.client = nil
		return err
	}
	return nil
}

// Tbl devolve a referência totalmente qualificada entre crases (`project.dataset.table`).
func (c *Client) Tbl(name string, seeds bool) (string, error) {
	if c.cfg.GCPProject == "" {
		return "", errors.New("GCP_PROJECT_ID não definido")
	}
	ds := c.cfg.BQDataset
	if seeds {
		ds = c.cfg.BQSeedsDataset
	}
	return fmt.Sprintf("`%s.%s.%s`", c.cfg.GCPProject, ds, name), nil
}

// QueryInto executa SQL parametrizado (@param) com MaximumBytesBilled explícito
// e popula `dest` (ponteiro para slice de structs com tags `bigquery:"..."`).
func (c *Client) QueryInto(ctx context.Context, sql string, params map[string]any, dest any) error {
	destVal := reflect.ValueOf(dest)
	if destVal.Kind() != reflect.Ptr || destVal.Elem().Kind() != reflect.Slice {
		return errors.New("dest deve ser ponteiro para slice")
	}

	cl, err := c.getClient(ctx)
	if err != nil {
		return err
	}

	q := cl.Query(sql)
	q.MaxBytesBilled = c.cfg.MaxBytesBilled
	if c.cfg.BQLocation != "" {
		q.Location = c.cfg.BQLocation
	}
	if len(params) > 0 {
		bqParams := make([]bigquery.QueryParameter, 0, len(params))
		for k, v := range params {
			bqParams = append(bqParams, bigquery.QueryParameter{Name: k, Value: v})
		}
		q.Parameters = bqParams
	}

	it, err := q.Read(ctx)
	if err != nil {
		return fmt.Errorf("erro executando query BigQuery: %w", err)
	}

	sliceVal := destVal.Elem()
	elemType := sliceVal.Type().Elem()
	for {
		elemPtr := reflect.New(elemType)
		loader := &structLoader{target: elemPtr.Elem()}
		err := it.Next(loader)
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return fmt.Errorf("erro lendo linha BigQuery: %w", err)
		}
		sliceVal = reflect.Append(sliceVal, elemPtr.Elem())
	}
	destVal.Elem().Set(sliceVal)
	return nil
}

type metaDateRow struct {
	Val bigquery.NullDate `bigquery:"val"`
}

func (c *Client) cachedMeta(ctx context.Context, kind, table, expr string) (*string, error) {
	key := kind + ":" + table
	now := c.nowFunc()

	if c.cfg.MetaTTL > 0 {
		c.metaMu.RLock()
		entry, ok := c.metaCache[key]
		c.metaMu.RUnlock()
		if ok && entry.expiresAt.After(now) {
			return cloneStrPtr(entry.value), nil
		}
	}

	tblRef, err := c.Tbl(table, false)
	if err != nil {
		return nil, err
	}
	var rows []metaDateRow
	if err := c.QueryInto(ctx, fmt.Sprintf("SELECT %s AS val FROM %s", expr, tblRef), nil, &rows); err != nil {
		return nil, err
	}

	var val *string
	if len(rows) > 0 && rows[0].Val.Valid {
		s := rows[0].Val.Date.String()
		val = &s
	}

	if c.cfg.MetaTTL > 0 {
		c.metaMu.Lock()
		c.metaCache[key] = cacheEntry{
			expiresAt: now.Add(c.cfg.MetaTTL),
			value:     cloneStrPtr(val),
		}
		c.metaMu.Unlock()
	}
	return val, nil
}

// MaxDate retorna MAX(date) em formato "YYYY-MM-DD" com cache TTL thread-safe.
func (c *Client) MaxDate(ctx context.Context, table string) (*string, error) {
	return c.cachedMeta(ctx, "max_date", table, "MAX(date)")
}

// MinDate retorna MIN(date) em formato "YYYY-MM-DD" com cache TTL thread-safe.
func (c *Client) MinDate(ctx context.Context, table string) (*string, error) {
	return c.cachedMeta(ctx, "min_date", table, "MIN(date)")
}

// Ready testa conectividade com BigQuery (SELECT 1, 0 bytes, timeout 3s),
// com cache (60s sucesso / 15s falha) e coalescing de chamadas simultâneas (spec 032).
func (c *Client) Ready(ctx context.Context) error {
	now := c.nowFunc()

	c.readyMu.Lock()
	if now.Before(c.readyExpires) {
		err := c.readyErr
		c.readyMu.Unlock()
		return err
	}
	if c.readyInFl != nil {
		fl := c.readyInFl
		c.readyMu.Unlock()
		select {
		case <-fl.done:
			return fl.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	fl := &readyFlight{done: make(chan struct{})}
	c.readyInFl = fl
	probeFn := c.readyProbeFn
	c.readyMu.Unlock()

	probeCtx, cancel := context.WithTimeout(ctx, ReadyTimeout)
	defer cancel()

	var err error
	if probeFn != nil {
		err = probeFn(probeCtx)
	} else {
		err = c.probeSelect1(probeCtx)
	}

	ttl := ReadySuccessTTL
	if err != nil {
		ttl = ReadyFailureTTL
	}

	c.readyMu.Lock()
	c.readyErr = err
	c.readyExpires = c.nowFunc().Add(ttl)
	fl.err = err
	close(fl.done)
	c.readyInFl = nil
	c.readyMu.Unlock()

	return err
}

func (c *Client) probeSelect1(ctx context.Context) error {
	cl, err := c.getClient(ctx)
	if err != nil {
		return err
	}
	q := cl.Query("SELECT 1")
	q.Labels = map[string]string{"probe": "readiness"}
	if c.cfg.BQLocation != "" {
		q.Location = c.cfg.BQLocation
	}
	it, err := q.Read(ctx)
	if err != nil {
		return err
	}
	var vals []bigquery.Value
	err = it.Next(&vals)
	if errors.Is(err, iterator.Done) {
		return nil
	}
	return err
}

// ParseCivilDate converte "YYYY-MM-DD" para civil.Date (parâmetro DATE nativo do BigQuery).
func ParseCivilDate(s string) (civil.Date, error) {
	return civil.ParseDate(s)
}

// NullFloatPtr converte bigquery.NullFloat64 para *float64 (nil se inválido/NaN).
func NullFloatPtr(n bigquery.NullFloat64) *float64 {
	if !n.Valid || math.IsNaN(n.Float64) || math.IsInf(n.Float64, 0) {
		return nil
	}
	v := n.Float64
	return &v
}

// NullStrPtr converte bigquery.NullString para *string.
func NullStrPtr(n bigquery.NullString) *string {
	if !n.Valid {
		return nil
	}
	v := n.StringVal
	return &v
}

// NullDatePtr converte bigquery.NullDate para *string ("YYYY-MM-DD").
func NullDatePtr(n bigquery.NullDate) *string {
	if !n.Valid {
		return nil
	}
	v := n.Date.String()
	return &v
}

// NullTimePtr converte bigquery.NullTimestamp para *time.Time (UTC).
func NullTimePtr(n bigquery.NullTimestamp) *time.Time {
	if !n.Valid {
		return nil
	}
	v := n.Timestamp.UTC()
	return &v
}

func cloneStrPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
