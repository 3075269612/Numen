package postgres

import (
	"testing"

	"github.com/pashagolub/pgxmock/v4"

	"numen/internal/core/memory"
)

func TestMemoryStoreWriteCreatesEntry(t *testing.T) {
	pool, mock := newMockPool(t)
	s := NewMemoryStore(pool, nil)
	req := memory.MemoryWriteRequest{
		UserID: "u1", RoleID: "default", Category: memory.CategoryEvent,
		Content: "hello", SourceTraceID: "trace-1", Confidence: 80,
	}
	mock.ExpectBegin()
	mock.ExpectExec("SELECT pg_advisory_xact_lock").
		WithArgs("memory:u1:default:EVENT").
		WillReturnResult(pgxmock.NewResult("SELECT", 0))
	mock.ExpectQuery("SELECT data FROM memory_entries").
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows([]string{"data"}))
	mock.ExpectQuery("SELECT COUNT").
		WithArgs("u1", "default", memory.CategoryEvent).
		WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec("INSERT INTO memory_entries").
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
			pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
			pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectCommit()
	if _, err := s.Write(req); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
