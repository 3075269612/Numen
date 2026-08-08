package postgres

import (
	"testing"

	"github.com/pashagolub/pgxmock/v4"

	corectx "numen/internal/core/context"
)

func TestSessionStoreAppendMessageTransaction(t *testing.T) {
	pool, mock := newMockPool(t)
	s := NewSessionStore(pool)
	session := corectx.Session{SessionID: "s1", UserID: "u1"}
	sessionData := mustJSON(session)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT data FROM sessions WHERE session_id = \\$1 FOR UPDATE").
		WithArgs("s1").
		WillReturnRows(pgxmock.NewRows([]string{"data"}).AddRow(sessionData))
	mock.ExpectQuery("SELECT COALESCE").
		WithArgs("s1").
		WillReturnRows(pgxmock.NewRows([]string{"seq"}).AddRow(0))
	mock.ExpectExec("INSERT INTO messages").
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectExec("UPDATE sessions SET last_message_at").
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()
	if err := s.AppendMessage("s1", corectx.Message{ID: "m1", Role: corectx.RoleUser, Content: "hi"}); err != nil {
		t.Fatalf("append message: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
