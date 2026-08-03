package agent_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"numen/internal/core/agent"
	corectx "numen/internal/core/context"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

func TestResumeInheritsUnfinishedToolCalls(t *testing.T) {
	tl := newTestLoop(t)
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		return corectx.ChatResponse{Content: "continued", Usage: corectx.UsageInfo{InputTokens: 10, OutputTokens: 5}}, nil
	}
	original := run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusInterrupted, Stage: run.StageInterrupted,
		CreatedAt: time.Now(), StartedAt: time.Now(), TraceID: run.NewTraceID(),
		MaxModelCalls: 10, MaxToolCalls: 20,
		ToolCalls: []tool.Call{{CallID: "call_unfinished", ToolName: "calculator", Status: tool.CallUnfinished}},
	}
	_ = tl.stores.Runs.Create(original)
	_ = tl.sessions.AppendMessage("s1", corectx.Message{
		ID: "assistant-1", Role: corectx.RoleAssistant,
		ToolCalls: []corectx.ToolCall{{ID: "call_unfinished", Name: "calculator"}},
		CreatedAt: time.Now(),
	})
	rt := &agent.DefaultRuntime{Loop: tl.loop, Runs: tl.stores.Runs, Traces: tl.stores.Traces, Sessions: tl.sessions}
	res, err := rt.Resume(context.Background(), original.RunID, "continue")
	if err != nil {
		t.Fatal(err)
	}
	if res.Run.ResumedFromRunID != original.RunID {
		t.Fatalf("resumedFromRunId=%s", res.Run.ResumedFromRunID)
	}
	if len(res.Run.ToolCalls) != 1 || res.Run.ToolCalls[0].Status != tool.CallUnfinished {
		t.Fatalf("unfinished calls not inherited: %+v", res.Run.ToolCalls)
	}
}

func TestCancelPreventsResume(t *testing.T) {
	tl := newTestLoop(t)
	original := run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusInterrupted, Stage: run.StageInterrupted,
		CreatedAt: time.Now(), TraceID: run.NewTraceID(),
		MaxModelCalls: 10, MaxToolCalls: 20,
		CancelledPermanent: true,
	}
	_ = tl.stores.Runs.Create(original)
	rt := &agent.DefaultRuntime{Loop: tl.loop, Runs: tl.stores.Runs, Traces: tl.stores.Traces, Sessions: tl.sessions}
	_, err := rt.Resume(context.Background(), original.RunID, "")
	if err == nil {
		t.Fatal("resume should fail for permanently cancelled run")
	}
	var ae *agent.Error
	if !errors.As(err, &ae) || ae.Code != agent.CodeResumeInvalid {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRuntimeRejectsActiveSessionRun(t *testing.T) {
	tl := newTestLoop(t)
	active := run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusRunning, Stage: run.StageStarted,
		CreatedAt: time.Now(), StartedAt: time.Now(), TraceID: run.NewTraceID(),
		MaxModelCalls: 10, MaxToolCalls: 20,
	}
	_ = tl.stores.Runs.Create(active)
	rt := &agent.DefaultRuntime{Loop: tl.loop, Runs: tl.stores.Runs, Traces: tl.stores.Traces, Sessions: tl.sessions}
	_, err := rt.Chat(context.Background(), agent.ChatInput{SessionID: "s1", UserID: "u1", Content: "x"})
	var ae *agent.Error
	if !errors.As(err, &ae) || ae.Code != agent.CodeRunActiveConflict {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRecoverMarksNonTerminalRunsFailed(t *testing.T) {
	tl := newTestLoop(t)
	active := run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusRunning, Stage: run.StageStarted,
		CreatedAt: time.Now(), StartedAt: time.Now(), TraceID: run.NewTraceID(),
	}
	_ = tl.stores.Runs.Create(active)
	rt := &agent.DefaultRuntime{Loop: tl.loop, Runs: tl.stores.Runs, Traces: tl.stores.Traces, Sessions: tl.sessions}
	if err := rt.Recover(); err != nil {
		t.Fatal(err)
	}
	got, err := tl.stores.Runs.Get(active.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != run.StatusFailed || got.Result.Kind != "crashed" {
		t.Fatalf("status=%s result=%+v", got.Status, got.Result)
	}
}
