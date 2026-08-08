package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"numen/internal/core/run"
)

// RunStore persists runs in PostgreSQL.
type RunStore struct {
	pool *Pool
}

// NewRunStore creates a PostgreSQL run store.
func NewRunStore(pool *Pool) *RunStore {
	return &RunStore{pool: pool}
}

func (s *RunStore) Create(r run.Run) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(context.Background(),
		`INSERT INTO runs (run_id, session_id, user_id, status, stage, created_at, started_at, ended_at, data)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		r.RunID, r.SessionID, r.UserID, r.Status, r.Stage, r.CreatedAt, nullableTime(r.StartedAt), nullableTime(r.EndedAt), data)
	if isUniqueViolation(err, "runs_active_session_unique") {
		return ErrActiveRunConflict
	}
	return err
}

func (s *RunStore) Get(id run.ID) (run.Run, error) {
	var data []byte
	err := s.pool.QueryRow(context.Background(),
		`SELECT data FROM runs WHERE run_id = $1`, id).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return run.Run{}, ErrNotFound
	}
	if err != nil {
		return run.Run{}, err
	}
	var r run.Run
	if err := json.Unmarshal(data, &r); err != nil {
		return run.Run{}, err
	}
	return r, nil
}

func (s *RunStore) List() ([]run.Run, error) {
	rows, err := s.pool.Query(context.Background(), `SELECT data FROM runs ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRuns(rows)
}

func (s *RunStore) ListBySession(sessionID run.SessionID) ([]run.Run, error) {
	rows, err := s.pool.Query(context.Background(),
		`SELECT data FROM runs WHERE session_id = $1 ORDER BY created_at`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRuns(rows)
}

func (s *RunStore) Update(r run.Run) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(context.Background(),
		`UPDATE runs SET session_id=$1, user_id=$2, status=$3, stage=$4, created_at=$5,
		        started_at=$6, ended_at=$7, data=$8
		 WHERE run_id=$9`,
		r.SessionID, r.UserID, r.Status, r.Stage, r.CreatedAt,
		nullableTime(r.StartedAt), nullableTime(r.EndedAt), data, r.RunID)
	if err != nil {
		if isUniqueViolation(err, "runs_active_session_unique") {
			return ErrActiveRunConflict
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *RunStore) UpdateIfNotTerminal(r run.Run) (bool, error) {
	data, err := json.Marshal(r)
	if err != nil {
		return false, err
	}
	tag, err := s.pool.Exec(context.Background(),
		`UPDATE runs SET session_id=$1, user_id=$2, status=$3, stage=$4, created_at=$5,
		        started_at=$6, ended_at=$7, data=$8
		 WHERE run_id=$9 AND status NOT IN
		       ('succeeded','failed','cancelled','timed_out','interrupted','budget_exceeded')`,
		r.SessionID, r.UserID, r.Status, r.Stage, r.CreatedAt,
		nullableTime(r.StartedAt), nullableTime(r.EndedAt), data, r.RunID)
	if err != nil {
		if isUniqueViolation(err, "runs_active_session_unique") {
			return false, ErrActiveRunConflict
		}
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	return true, nil
}

func scanRuns(rows pgx.Rows) ([]run.Run, error) {
	out := make([]run.Run, 0)
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var r run.Run
		if err := json.Unmarshal(data, &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
