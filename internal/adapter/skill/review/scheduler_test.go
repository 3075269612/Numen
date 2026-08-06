package review

import (
	"context"
	"errors"
	"testing"
	"time"

	memfile "numen/internal/adapter/memory/file"
	sessionmemory "numen/internal/adapter/session/memory"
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
		TraceID: "trace_1", Status: run.StatusSucceeded, ToolCallCount: 3,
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
		TraceID: "trace_2", Status: run.StatusSucceeded, ToolCallCount: 3,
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
		TraceID: "trace_3", Status: run.StatusSucceeded, ToolCallCount: 3,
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
			if found {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("review did not reach failed state with finish trace")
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
		TraceID: "trace_4", Status: run.StatusSucceeded, ToolCallCount: 3,
	})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		review, err := reviews.Get("review-r4")
		if err == nil && review.Status == skill.ReviewFailed && len(got) == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 onTrace events, got %+v", got)
	}
	if got[0].Action != run.ReviewTriggered ||
		got[1].EventType != run.EventBackgroundReviewStarted ||
		got[2].EventType != run.EventBackgroundReviewFinished {
		t.Fatalf("unexpected onTrace events: %+v", got)
	}
}

func TestSchedulerSkipsLowActivity(t *testing.T) {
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
		RunID: "r-low", SessionID: "s-low", UserID: "u-low",
		TraceID: "trace-low", Status: run.StatusSucceeded,
	})
	if _, err := reviews.Get("review-r-low"); !errors.Is(err, skill.ErrNotFound) {
		t.Fatalf("low activity should not create review: %v", err)
	}
	all, _ := traces.ListByRun("r-low")
	found := false
	for _, tr := range all {
		if tr.Action == run.ReviewSkipped {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected review_skipped trace, got %+v", all)
	}
}

func TestSchedulerExplicitSignalUsesHighConfidence(t *testing.T) {
	mem, _ := memfile.New(t.TempDir())
	skills := &fakeSkillStore{}
	reviews := NewMemoryReviewStore()
	sessions := sessionmemory.New()
	_ = sessions.Create(corectx.Session{SessionID: "s-exp", UserID: "u-exp", CreatedAt: time.Now()})
	_ = sessions.AppendMessage("s-exp", corectx.Message{
		ID: "m1", Role: corectx.RoleUser, Content: "请记住我以后回复要简洁",
	})
	s := &Scheduler{
		Reviews:  reviews,
		Applier:  New(mem, skills),
		Client:   &fakeReviewClient{},
		Enabled:  true,
		RoleID:   "default",
		Sessions: sessions,
	}
	s.OnRunFinished(run.Run{
		RunID: "r-exp", SessionID: "s-exp", UserID: "u-exp",
		TraceID: "trace-exp", Status: run.StatusSucceeded,
	})
	deadline := time.Now().Add(2 * time.Second)
	var review skill.ExperienceReview
	for time.Now().Before(deadline) {
		cur, err := reviews.Get("review-r-exp")
		if err == nil && cur.Status == skill.ReviewSucceeded {
			review = cur
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if review.ReviewID == "" {
		t.Fatal("explicit review did not succeed")
	}
	if review.TriggerKind != skill.ReviewTriggerExplicit {
		t.Fatalf("expected explicit trigger, got %s", review.TriggerKind)
	}
	if len(review.MemoryWrites) == 0 || review.MemoryWrites[0].Confidence != 90 {
		t.Fatalf("expected explicit confidence 90, got %+v", review.MemoryWrites)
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
