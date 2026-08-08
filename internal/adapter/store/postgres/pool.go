package postgres

import (
	"context"
	_ "embed"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schemaSQL string

// Queryer is the small SQL surface used by all shared stores.
type Queryer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Pool wraps a Queryer and owns schema initialization.
type Pool struct {
	q   Queryer
	dsn string
}

// Connect creates a pool, pings it, and applies the embedded schema.
func Connect(ctx context.Context, dsn string) (*Pool, error) {
	if dsn == "" {
		return nil, fmt.Errorf("db-url is required for shared store")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse db-url: %w", err)
	}
	cfg.MaxConns = 8
	cfg.MinConns = 1
	cfg.MaxConnLifetime = 30 * time.Minute
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create db pool: %w", err)
	}
	pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping shared store: %w", err)
	}
	if _, err := pool.Exec(ctx, schemaSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("apply shared store schema: %w", err)
	}
	return &Pool{q: pool, dsn: dsn}, nil
}

// Exec delegates to the underlying querier.
func (p *Pool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return p.q.Exec(ctx, sql, args...)
}

// Query delegates to the underlying querier.
func (p *Pool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return p.q.Query(ctx, sql, args...)
}

// QueryRow delegates to the underlying querier.
func (p *Pool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return p.q.QueryRow(ctx, sql, args...)
}

// Begin delegates to the underlying querier.
func (p *Pool) Begin(ctx context.Context) (pgx.Tx, error) {
	return p.q.Begin(ctx)
}

// Close closes the underlying pool when available.
func (p *Pool) Close() {
	if p == nil || p.q == nil {
		return
	}
	if c, ok := p.q.(interface{ Close() }); ok {
		c.Close()
	}
}

// DSN returns the configured connection string.
func (p *Pool) DSN() string {
	if p == nil {
		return ""
	}
	return p.dsn
}
