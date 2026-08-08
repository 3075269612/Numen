package postgres

import (
	"testing"

	"github.com/pashagolub/pgxmock/v4"

	"numen/internal/core/run"
)

func TestTraceStoreAppendAssignsStep(t *testing.T) {
	pool, mock := newMockPool(t)
	s := NewTraceStore(pool)
	tr := run.Trace{TraceID: "trace-1", RunID: "run-1", SessionID: "s1", Step: -1}
	mock.ExpectBegin()
	mock.ExpectExec("SELECT pg_advisory_xact_lock").
		WithArgs("trace:run-1").
		WillReturnResult(pgxmock.NewResult("SELECT", 0))
	mock.ExpectQuery("SELECT COALESCE").
		WithArgs("run-1").
		WillReturnRows(pgxmock.NewRows([]string{"step"}).AddRow(0))
	mock.ExpectExec("INSERT INTO traces").
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectCommit()
	if err := s.Append(tr); err != nil {
		t.Fatalf("append: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
