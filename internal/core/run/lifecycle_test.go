package run_test

import (
	"context"
	"testing"
	"time"

	"numen/internal/adapter/store/file"
	"numen/internal/adapter/tool/dispatcher"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

func TestStartStatusAndIdempotentCancel(t *testing.T) {
	svc, _ := newTestService(t)
	r, err := svc.Start(context.Background(), "s1", "u1", 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	done := waitStatus(t, svc, r.RunID, run.StatusSucceeded)
	if done.SessionID != "s1" || done.UserID != "u1" {
		t.Fatalf("context mismatch: %+v", done)
	}
	again, err := svc.Cancel(r.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if again.Status != run.StatusSucceeded {
		t.Fatalf("cancel after terminal changed status: %s", again.Status)
	}
}

func TestCancelRunningRun(t *testing.T) {
	svc, m := newTestService(t)
	reg := tool.NewRegistry()
	_ = reg.Register(sleepTool("slow", 10*time.Second))
	d := newDispatcher(reg, m)
	svc.Dispatcher = d

	r, err := svc.Start(context.Background(), "s1", "u1", 0, 0, []tool.Call{{ToolName: "slow"}})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	cancelled, err := svc.Cancel(r.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != run.StatusCancelled {
		t.Fatalf("expected cancelled, got %s", cancelled.Status)
	}
	again, err := svc.Cancel(r.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if again.Status != run.StatusCancelled {
		t.Fatalf("second cancel changed status: %s", again.Status)
	}
}

func TestRunTimeout(t *testing.T) {
	svc, m := newTestService(t)
	reg := tool.NewRegistry()
	_ = reg.Register(sleepTool("slow", 2*time.Second))
	svc.Dispatcher = newDispatcher(reg, m)

	r, err := svc.Start(context.Background(), "s1", "u1", 50*time.Millisecond, time.Second, []tool.Call{{ToolName: "slow"}})
	if err != nil {
		t.Fatal(err)
	}
	done := waitStatus(t, svc, r.RunID, run.StatusTimedOut)
	if done.Result.Kind != "timed_out" {
		t.Fatalf("unexpected result %+v", done.Result)
	}
}

func TestToolTimeoutDoesNotKillRun(t *testing.T) {
	svc, m := newTestService(t)
	reg := tool.NewRegistry()
	_ = reg.Register(sleepTool("slow", 500*time.Millisecond))
	_ = reg.Register(&fakeTool{name: "echo", risk: tool.RiskLow})
	svc.Dispatcher = newDispatcher(reg, m)

	r, err := svc.Start(context.Background(), "s1", "u1", 0, 30*time.Millisecond, []tool.Call{
		{ToolName: "slow"},
		{ToolName: "echo"},
	})
	if err != nil {
		t.Fatal(err)
	}
	done := waitStatus(t, svc, r.RunID, run.StatusFailed)
	for _, c := range done.ToolCalls {
		if c.ToolName == "slow" && c.Result.ErrorKind != tool.KindTimeout {
			t.Fatalf("expected timeout for slow tool, got %+v", c.Result)
		}
		if c.ToolName == "echo" && c.Result.Kind != "success" {
			t.Fatalf("echo should succeed, got %+v", c.Result)
		}
	}
}

func TestCrossProcessCancel(t *testing.T) {
	root := t.TempDir()
	st, err := file.New(root)
	if err != nil {
		t.Fatal(err)
	}
	reg := tool.NewRegistry()
	_ = reg.Register(sleepTool("slow", 10*time.Second))

	d := dispatcher.New(reg, st.Approvals, st.Traces)
	d.PollInterval = time.Millisecond
	svcA := run.NewService(st.Runs, st.Traces, st.Approvals, d)
	r, err := svcA.Start(context.Background(), "s1", "u1", 0, 30*time.Second, []tool.Call{{ToolName: "slow"}})
	if err != nil {
		t.Fatal(err)
	}

	// A second service instance sharing the file store acts like another process.
	d2 := dispatcher.New(reg, st.Approvals, st.Traces)
	svcB := run.NewService(st.Runs, st.Traces, st.Approvals, d2)
	if _, err := svcB.Cancel(r.RunID); err != nil {
		t.Fatal(err)
	}
	done := waitStatus(t, svcA, r.RunID, run.StatusCancelled)
	if done.Result.Kind != "cancelled" {
		t.Fatalf("unexpected result: %+v", done.Result)
	}
	waitTraceEvent(t, st.Traces, string(r.RunID), run.EventRunFailed)
}

func TestRecoverMarksNonTerminalRunsFailed(t *testing.T) {
	root := t.TempDir()
	st, err := file.New(root)
	if err != nil {
		t.Fatal(err)
	}
	active := run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusRunning, Stage: run.StageStarted,
		CreatedAt: time.Now(), StartedAt: time.Now(), TraceID: run.NewTraceID(),
	}
	if err := st.Runs.Create(active); err != nil {
		t.Fatal(err)
	}
	svc := run.NewService(st.Runs, st.Traces, st.Approvals, nil)
	if err := svc.Recover(); err != nil {
		t.Fatal(err)
	}
	got, err := st.Runs.Get(active.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != run.StatusFailed || got.Result.Kind != "crashed" {
		t.Fatalf("status=%s result=%+v", got.Status, got.Result)
	}
}

func TestToolOnlyRunEmitsTypedEvents(t *testing.T) {
	svc, m := newTestService(t)
	r, err := svc.Start(context.Background(), "s1", "u1", 0, 0, []tool.Call{{ToolName: "echo"}})
	if err != nil {
		t.Fatal(err)
	}
	waitStatus(t, svc, r.RunID, run.StatusSucceeded)
	traces, _ := m.Traces.ListByRun(string(r.RunID))
	types := map[run.EventType]bool{}
	for _, tr := range traces {
		types[tr.EventType] = true
	}
	for _, want := range []run.EventType{
		run.EventRunStarted,
		run.EventToolCallReceived,
		run.EventToolExecutionStarted,
		run.EventToolExecutionFinished,
		run.EventFinalResponse,
	} {
		if !types[want] {
			t.Fatalf("missing typed event %s in %v", want, types)
		}
	}
	if types[run.EventModelRequested] {
		t.Fatalf("tool-only run must not emit model events: %v", types)
	}
	for i, tr := range traces {
		if tr.Step != i {
			t.Fatalf("step %d expected, got %d", i, tr.Step)
		}
	}
}

func TestPermissionDeniedIsStructuredFailure(t *testing.T) {
	svc, m := newTestService(t)
	reg := tool.NewRegistry()
	_ = reg.Register(&fakeTool{
		name: "deny", risk: tool.RiskLow,
		fn: func(context.Context, map[string]any) tool.Result {
			return tool.Denied("DENIED", "denied by policy")
		},
	})
	svc.Dispatcher = newDispatcher(reg, m)
	r, err := svc.Start(context.Background(), "s1", "u1", 0, 0, []tool.Call{{ToolName: "deny"}})
	if err != nil {
		t.Fatal(err)
	}
	done := waitStatus(t, svc, r.RunID, run.StatusFailed)
	if len(done.ToolCalls) != 1 || done.ToolCalls[0].Result.Status != tool.ResultDenied {
		t.Fatalf("expected denied result, got %+v", done.ToolCalls)
	}
}
