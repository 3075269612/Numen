package review

import (
	"testing"
	"time"

	"numen/internal/core/skill"
)

func TestFileReviewStoreLatestPerReview(t *testing.T) {
	root := t.TempDir()
	first := NewFileReviewStore(root)
	now := time.Now()
	if err := first.Save(skill.ExperienceReview{
		ReviewID: "review-r1", RunID: "r1", Status: skill.ReviewPending, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := first.Save(skill.ExperienceReview{
		ReviewID: "review-r1", RunID: "r1", Status: skill.ReviewSucceeded,
		TriggerKind: skill.ReviewTriggerExplicit, CreatedAt: now.Add(time.Second),
	}); err != nil {
		t.Fatal(err)
	}

	second := NewFileReviewStore(root)
	list, err := second.ListByRun("r1")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Status != skill.ReviewSucceeded {
		t.Fatalf("expected latest snapshot, got %+v", list)
	}
	got, err := second.Get("review-r1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != skill.ReviewSucceeded || got.TriggerKind != skill.ReviewTriggerExplicit {
		t.Fatalf("unexpected review: %+v", got)
	}
}

func TestFileReviewStoreGetMissing(t *testing.T) {
	s := NewFileReviewStore(t.TempDir())
	if _, err := s.Get("missing"); err != skill.ErrNotFound {
		t.Fatalf("expected not found, got %v", err)
	}
}
