package review

import (
	"context"
	"testing"
	"time"

	memfile "numen/internal/adapter/memory/file"
	corectx "numen/internal/core/context"
	"numen/internal/core/run"
	"numen/internal/core/skill"
)

func TestSchedulerRunsReviewAfterRun(t *testing.T) {
	mem, _ := memfile.New(t.TempDir())
	skills := &fakeSkillStore{}
	reviews := NewMemoryReviewStore()
	s := &Scheduler{
		Reviews: reviews,
		Applier: New(mem, skills),
		Enabled: true,
		RoleID:  "default",
	}
	s.OnRunFinished(run.Run{
		RunID: "r1", SessionID: "s1", UserID: "u1",
		TraceID: "trace_1", Status: run.StatusSucceeded,
	})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		review, err := reviews.Get("review-r1")
		if err == nil && review.Status == skill.ReviewSucceeded {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("review did not reach succeeded state")
}

func TestSchedulerBuildsSkillWritePlansFromModel(t *testing.T) {
	mem, _ := memfile.New(t.TempDir())
	skills := &fakeSkillStore{}
	reviews := NewMemoryReviewStore()
	s := &Scheduler{
		Reviews: reviews,
		Applier: New(mem, skills),
		Client:  &fakeReviewClient{},
		Enabled: true,
		RoleID:  "default",
	}
	s.OnRunFinished(run.Run{
		RunID: "r2", SessionID: "s2", UserID: "u2",
		TraceID: "trace_2", Status: run.StatusSucceeded,
	})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		review, err := reviews.Get("review-r2")
		if err == nil && review.Status == skill.ReviewSucceeded {
			if len(review.SkillWrites) == 0 {
				t.Fatalf("expected skill write plans: %+v", review)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("review with skill plans did not succeed")
}

type fakeReviewClient struct{}

func (f *fakeReviewClient) Chat(_ context.Context, _ corectx.ChatRequest) (corectx.ChatResponse, error) {
	return corectx.ChatResponse{Content: `{"memory_writes":[{"category":"EVENT","content":"fact"}],"skill_writes":[{"skill_id":"review-skill","name":"Review","description":"desc","body":"# Review"}]}`}, nil
}
