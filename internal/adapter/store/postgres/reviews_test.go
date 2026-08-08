package postgres

import (
	"testing"

	"github.com/pashagolub/pgxmock/v4"

	coreskill "numen/internal/core/skill"
)

func TestReviewStoreSave(t *testing.T) {
	pool, mock := newMockPool(t)
	s := NewReviewStore(pool)
	review := coreskill.ExperienceReview{ReviewID: "review-1", RunID: "run-1", Status: coreskill.ReviewPending}
	mock.ExpectExec("INSERT INTO reviews").
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
			pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	if err := s.Save(review); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
