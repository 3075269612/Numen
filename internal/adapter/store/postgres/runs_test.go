package postgres

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v4"

	"numen/internal/core/run"
)

func TestRunStoreCreate(t *testing.T) {
	pool, mock := newMockPool(t)
	s := NewRunStore(pool)
	r := run.Run{
		RunID: "run-1", SessionID: "s1", UserID: "u1",
		Status: run.StatusRunning, CreatedAt: time.Now(),
	}
	data, _ := json.Marshal(r)
	mock.ExpectExec("INSERT INTO runs").
		WithArgs(r.RunID, r.SessionID, r.UserID, r.Status, r.Stage, r.CreatedAt, nil, nil, data).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	if err := s.Create(r); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestRunStoreCreateActiveConflict(t *testing.T) {
	pool, mock := newMockPool(t)
	s := NewRunStore(pool)
	r := run.Run{RunID: "run-2", SessionID: "s2", UserID: "u1", Status: run.StatusRunning}
	data, _ := json.Marshal(r)
	mock.ExpectExec("INSERT INTO runs").
		WithArgs(r.RunID, r.SessionID, r.UserID, r.Status, r.Stage, r.CreatedAt, nil, nil, data).
		WillReturnError(&pgconn.PgError{Code: "23505", ConstraintName: "runs_active_session_unique"})
	if err := s.Create(r); !errors.Is(err, ErrActiveRunConflict) {
		t.Fatalf("expected active run conflict, got %v", err)
	}
}

func TestRunStoreGetNotFound(t *testing.T) {
	pool, mock := newMockPool(t)
	s := NewRunStore(pool)
	mock.ExpectQuery("SELECT data FROM runs WHERE run_id = \\$1").
		WithArgs(run.ID("missing")).
		WillReturnRows(pgxmock.NewRows([]string{"data"}))
	if _, err := s.Get(run.ID("missing")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}
