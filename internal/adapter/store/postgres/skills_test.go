package postgres

import (
	"testing"

	"github.com/pashagolub/pgxmock/v4"

	coreskill "numen/internal/core/skill"
)

func TestSkillStoreCreateDraft(t *testing.T) {
	pool, mock := newMockPool(t)
	s := NewSkillStore(pool, nil)
	doc := coreskill.SkillDocument{
		SkillID: "demo", Name: "Demo", Description: "Demo skill",
		Body: "# Demo\nbody", SourceTraceID: "trace-1",
	}
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO skills").
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
			pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
			pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectExec("INSERT INTO skill_sources").
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
			pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectCommit()
	if err := s.CreateDraft(doc); err != nil {
		t.Fatalf("create draft: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
