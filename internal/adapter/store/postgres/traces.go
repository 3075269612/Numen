package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"numen/internal/core/run"
)

// TraceStore persists traces in PostgreSQL.
type TraceStore struct {
	pool *Pool
}

// NewTraceStore creates a PostgreSQL trace store.
func NewTraceStore(pool *Pool) *TraceStore {
	return &TraceStore{pool: pool}
}

func (s *TraceStore) Append(t run.Trace) error {
	if t.Step >= 0 {
		return s.insertTrace(context.Background(), t)
	}
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "trace:"+t.RunID); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx,
		`SELECT COALESCE(MAX(step), -1) + 1 FROM traces WHERE run_id = $1`, t.RunID).Scan(&t.Step); err != nil {
		return err
	}
	if err := insertTraceTx(ctx, tx, t); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *TraceStore) ListAll(query ...run.TraceQuery) ([]run.Trace, error) {
	out, err := s.queryTraces(context.Background(), `SELECT data FROM traces ORDER BY timestamp, step, trace_id`)
	if err != nil {
		return nil, err
	}
	if len(query) == 0 {
		return out, nil
	}
	return run.PageTraces(out, query[0]).Items, nil
}

func (s *TraceStore) ListByRun(runID string, query ...run.TraceQuery) ([]run.Trace, error) {
	out, err := s.queryTraces(context.Background(),
		`SELECT data FROM traces WHERE run_id = $1 ORDER BY timestamp, step, trace_id`, runID)
	if err != nil {
		return nil, err
	}
	if len(query) == 0 {
		return out, nil
	}
	return run.PageTraces(out, query[0]).Items, nil
}

func (s *TraceStore) ListBySession(sessionID string, query ...run.TraceQuery) ([]run.Trace, error) {
	out, err := s.queryTraces(context.Background(),
		`SELECT data FROM traces WHERE session_id = $1 ORDER BY timestamp, step, trace_id`, sessionID)
	if err != nil {
		return nil, err
	}
	if len(query) == 0 {
		return out, nil
	}
	return run.PageTraces(out, query[0]).Items, nil
}

func (s *TraceStore) Get(traceID string) (run.Trace, error) {
	var data []byte
	err := s.pool.QueryRow(context.Background(),
		`SELECT data FROM traces WHERE trace_id = $1`, traceID).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return run.Trace{}, ErrNotFound
	}
	if err != nil {
		return run.Trace{}, err
	}
	var t run.Trace
	if err := json.Unmarshal(data, &t); err != nil {
		return run.Trace{}, err
	}
	return t, nil
}

func (s *TraceStore) insertTrace(ctx context.Context, t run.Trace) error {
	return insertTraceTx(ctx, s.pool, t)
}

func insertTraceTx(ctx context.Context, q pgxQuerier, t run.Trace) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx,
		`INSERT INTO traces (trace_id, run_id, session_id, step, event_type, timestamp, data)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 ON CONFLICT (trace_id) DO NOTHING`,
		t.TraceID, t.RunID, t.SessionID, t.Step, t.EventType, t.Timestamp, data)
	return err
}

func (s *TraceStore) queryTraces(ctx context.Context, sql string, args ...any) ([]run.Trace, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]run.Trace, 0)
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var t run.Trace
		if err := json.Unmarshal(data, &t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type pgxQuerier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}
