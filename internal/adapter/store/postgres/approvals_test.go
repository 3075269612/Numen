package postgres

import (
	"testing"

	"github.com/pashagolub/pgxmock/v4"

	"numen/internal/core/approval"
)

func TestApprovalStoreUpdatePendingSuccess(t *testing.T) {
	pool, mock := newMockPool(t)
	s := NewApprovalStore(pool)
	a := approval.Request{
		ApprovalID: "approval-1", CallID: "call-1", RunID: "run-1",
		Status: approval.StatusApproved, DecidedBy: "admin",
	}
	mock.ExpectExec("UPDATE approvals SET status").
		WithArgs(a.Status, pgxmock.AnyArg(), a.ApprovalID).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	if err := s.Update(a); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestApprovalStoreUpdateConflict(t *testing.T) {
	pool, mock := newMockPool(t)
	s := NewApprovalStore(pool)
	a := approval.Request{
		ApprovalID: "approval-1", CallID: "call-1", RunID: "run-1",
		Status: approval.StatusApproved, DecidedBy: "admin",
	}
	current := approval.Request{
		ApprovalID: "approval-1", CallID: "call-1", RunID: "run-1",
		Status: approval.StatusRejected, DecidedBy: "other",
	}
	data := mustJSON(current)
	mock.ExpectExec("UPDATE approvals SET status").
		WithArgs(a.Status, pgxmock.AnyArg(), a.ApprovalID).
		WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	mock.ExpectQuery("SELECT data FROM approvals WHERE approval_id").
		WithArgs(a.ApprovalID).
		WillReturnRows(pgxmock.NewRows([]string{"data"}).AddRow(data))
	if err := s.Update(a); err == nil {
		t.Fatal("expected approval conflict")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
