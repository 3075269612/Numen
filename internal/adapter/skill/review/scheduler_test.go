package review

import (
	"context"
	"errors"
	"testing"
	"time"

	memfile "numen/internal/adapter/memory/file"
	storemem "numen/internal/adapter/store/memory"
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

func TestSchedulerFailureOnlyWritesTrace(t *testing.T) {
	_, _ = memfile.New(t.TempDir())
	reviews := NewMemoryReviewStore()
	traces := storemem.NewTraceStore()
	s := &Scheduler{
		Reviews: reviews,
		Applier: &failingApplier{},
		Traces:  traces,
		Enabled: true,
		RoleID:  "default",
	}
	s.OnRunFinished(run.Run{
		RunID: "r3", SessionID: "s3", UserID: "u3",
		TraceID: "trace_3", Status: run.StatusSucceeded,
	})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		review, err := reviews.Get("review-r3")
		if err == nil && review.Status == skill.ReviewFailed {
			all, _ := traces.ListByRun("r3")
			found := false
			for _, tr := range all {
				if tr.EventType == run.EventBackgroundReviewFinished {
					found = true
				}
			}
			if !found {
				t.Fatalf("review failure trace missing: %+v", all)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("review did not reach failed state")
}

func TestSchedulerOnTraceReceivesReviewEvents(t *testing.T) {
	reviews := NewMemoryReviewStore()
	traces := storemem.NewTraceStore()
	var got []run.Trace
	s := &Scheduler{
		Reviews: reviews,
		Applier: &failingApplier{},
		Traces:  traces,
		Enabled: true,
		RoleID:  "default",
		OnTrace: func(tr run.Trace) { got = append(got, tr) },
	}
	s.OnRunFinished(run.Run{
		RunID: "r4", SessionID: "s4", UserID: "u4",
		TraceID: "trace_4", Status: run.StatusSucceeded,
	})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		review, err := reviews.Get("review-r4")
		if err == nil && review.Status == skill.ReviewFailed && len(got) == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 onTrace events, got %+v", got)
	}
	if got[0].EventType != run.EventBackgroundReviewStarted || got[1].EventType != run.EventBackgroundReviewFinished {
		t.Fatalf("unexpected onTrace events: %+v", got)
	}
}

type fakeReviewClient struct{}

func (f *fakeReviewClient) Chat(_ context.Context, _ corectx.ChatRequest) (corectx.ChatResponse, error) {
	return corectx.ChatResponse{Content: `{"memory_writes":[{"category":"EVENT","content":"fact"}],"skill_writes":[{"skill_id":"review-skill","name":"Review","description":"desc","body":"# Review"}]}`}, nil
}

func (f *fakeReviewClient) Stream(_ context.Context, _ corectx.ChatRequest, _ corectx.StreamCallback) (corectx.ChatResponse, error) {
	return f.Chat(context.Background(), corectx.ChatRequest{})
}

type failingApplier struct{}

func (f *failingApplier) Apply(_ skill.ExperienceReview) (skill.ApplyResult, error) {
	return skill.ApplyResult{}, errors.New("review failed")
}
