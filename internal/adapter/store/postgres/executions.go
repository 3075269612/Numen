package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"numen/internal/core/tool"
)

// ExecutionStore persists tool execution records in PostgreSQL.
type ExecutionStore struct {
	pool *Pool
}

// NewExecutionStore creates a PostgreSQL tool execution store.
func NewExecutionStore(pool *Pool) *ExecutionStore {
	return &ExecutionStore{pool: pool}
}

func (s *ExecutionStore) Record(r tool.ToolExecutionRecord) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(context.Background(),
		`INSERT INTO tool_executions (record_id, run_id, session_id, tool_name, call_id, started_at, data)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 ON CONFLICT (record_id) DO NOTHING`,
		r.RecordID, r.RunID, r.SessionID, r.ToolName, r.CallID, r.StartedAt, data)
	return err
}

func (s *ExecutionStore) ListAll(query ...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	out, err := s.queryExecutions(context.Background(),
		`SELECT data FROM tool_executions ORDER BY started_at, record_id`)
	if err != nil {
		return nil, err
	}
	return pageRecords(out, query)
}

func (s *ExecutionStore) FindByRun(runID string, query ...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	out, err := s.queryExecutions(context.Background(),
		`SELECT data FROM tool_executions WHERE run_id = $1 ORDER BY started_at, record_id`, runID)
	if err != nil {
		return nil, err
	}
	return pageRecords(out, query)
}

func (s *ExecutionStore) FindBySession(sessionID string, query ...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	out, err := s.queryExecutions(context.Background(),
		`SELECT data FROM tool_executions WHERE session_id = $1 ORDER BY started_at, record_id`, sessionID)
	if err != nil {
		return nil, err
	}
	return pageRecords(out, query)
}

func (s *ExecutionStore) FindByTool(toolName string, query ...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	out, err := s.queryExecutions(context.Background(),
		`SELECT data FROM tool_executions WHERE tool_name = $1 ORDER BY started_at, record_id`, toolName)
	if err != nil {
		return nil, err
	}
	return pageRecords(out, query)
}

func (s *ExecutionStore) FindByCall(callID string) (tool.ToolExecutionRecord, error) {
	var data []byte
	err := s.pool.QueryRow(context.Background(),
		`SELECT data FROM tool_executions WHERE call_id = $1`, callID).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return tool.ToolExecutionRecord{}, ErrNotFound
	}
	if err != nil {
		return tool.ToolExecutionRecord{}, err
	}
	var r tool.ToolExecutionRecord
	if err := json.Unmarshal(data, &r); err != nil {
		return tool.ToolExecutionRecord{}, err
	}
	return r, nil
}

func (s *ExecutionStore) queryExecutions(ctx context.Context, sql string, args ...any) ([]tool.ToolExecutionRecord, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]tool.ToolExecutionRecord, 0)
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var r tool.ToolExecutionRecord
		if err := json.Unmarshal(data, &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func pageRecords(all []tool.ToolExecutionRecord, query []tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	if len(query) == 0 {
		return all, nil
	}
	return tool.PageToolRecords(all, query[0]).Items, nil
}
