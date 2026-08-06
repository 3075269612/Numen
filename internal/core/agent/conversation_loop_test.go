package agent_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	defaultcompress "numen/internal/adapter/compression/default"
	fakemodel "numen/internal/adapter/model/fake"
	openaimodel "numen/internal/adapter/model/openai"
	personamemory "numen/internal/adapter/persona/memory"
	defaultprompt "numen/internal/adapter/prompt/default"
	sessionmem "numen/internal/adapter/session/memory"
	"numen/internal/adapter/store/memory"
	"numen/internal/adapter/tool/dispatcher"
	"numen/internal/core/agent"
	corectx "numen/internal/core/context"
	"numen/internal/core/persona"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

type recordingSink struct {
	mu     sync.Mutex
	events []agent.StreamEvent
}

type failingSink struct {
	failed bool
}

func (s *failingSink) Emit(_ context.Context, _ agent.StreamEvent) error {
	if !s.failed {
		s.failed = true
		return errors.New("client disconnected")
	}
	return nil
}

func (s *recordingSink) Emit(_ context.Context, ev agent.StreamEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, ev)
	return nil
}

func (s *recordingSink) types() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.events))
	for _, e := range s.events {
		out = append(out, string(e.Type))
	}
	return out
}

type testLoop struct {
	loop       *agent.ConversationLoop
	stores     *memory.Stores
	sessions   *sessionmem.Store
	model      *fakemodel.Client
	reg        *tool.Registry
	dispatcher tool.Dispatcher
}

func newTestLoop(t *testing.T) *testLoop {
	t.Helper()
	stores := memory.New()
	sessions := sessionmem.New()
	if err := sessions.Create(corectx.Session{SessionID: "s1", UserID: "u1", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	reg := tool.NewRegistry()
	if err := reg.Register(&fakeTool{name: "calculator", fn: func(_ context.Context, _ map[string]any) tool.Result {
		return tool.Success(map[string]any{"value": 3})
	}}); err != nil {
		t.Fatal(err)
	}
	d := dispatcher.New(reg, stores.Approvals, stores.Traces)
	d.PollInterval = time.Millisecond
	model := fakemodel.New()
	return &testLoop{
		loop: &agent.ConversationLoop{
			Model:        model,
			Prompt:       defaultprompt.New(),
			Dispatcher:   d,
			Tools:        reg,
			Sessions:     sessions,
			Runs:         stores.Runs,
			Traces:       stores.Traces,
			Executions:   stores.Executions,
			Checkpoints:  defaultcompress.NewMemoryCheckpointStore(),
			Compressor:   defaultcompress.New(),
			Policy:       corectx.DefaultCompressionPolicy(),
			MemoryWriter: nil,
		},
		stores:     stores,
		sessions:   sessions,
		model:      model,
		reg:        reg,
		dispatcher: d,
	}
}

func (tl *testLoop) startRun(t *testing.T, signal *agent.InterruptSignal, input agent.ChatInput) (agent.RunResult, error) {
	t.Helper()
	r := run.Run{
		RunID:         run.NewRunID(),
		SessionID:     "s1",
		UserID:        "u1",
		RoleID:        input.RoleID,
		Status:        run.StatusRunning,
		Stage:         run.StageStarted,
		CreatedAt:     time.Now(),
		StartedAt:     time.Now(),
		TraceID:       run.NewTraceID(),
		MaxModelCalls: 10,
		MaxToolCalls:  20,
		ToolTimeout:   run.Duration(time.Second),
	}
	if err := tl.stores.Runs.Create(r); err != nil {
		t.Fatal(err)
	}
	if err := tl.sessions.AppendMessage("s1", corectx.Message{
		ID: "user-1", Role: corectx.RoleUser, Content: input.Content, CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	return tl.loop.Run(context.Background(), &r, signal, input)
}

func TestPlainChatAndStreamShareOneLoop(t *testing.T) {
	plain := newTestLoop(t)
	plain.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		return corectx.ChatResponse{Content: "hello", Usage: corectx.UsageInfo{InputTokens: 100, OutputTokens: 10}}, nil
	}
	plainRes, err := plain.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "hi"})
	if err != nil {
		t.Fatal(err)
	}

	stream := newTestLoop(t)
	stream.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		return corectx.ChatResponse{Content: "hello", Usage: corectx.UsageInfo{InputTokens: 100, OutputTokens: 10}}, nil
	}
	sink := &recordingSink{}
	streamRes, err := stream.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "hi", EventSink: sink})
	if err != nil {
		t.Fatal(err)
	}
	if plainRes.Run.Status != run.StatusSucceeded || streamRes.Run.Status != run.StatusSucceeded {
		t.Fatalf("plain=%s stream=%s", plainRes.Run.Status, streamRes.Run.Status)
	}
	if string(plainRes.Run.Stage) != string(streamRes.Run.Stage) {
		t.Fatalf("stage mismatch: plain=%s stream=%s", plainRes.Run.Stage, streamRes.Run.Stage)
	}
	plainTraces, _ := plain.stores.Traces.ListByRun(string(plainRes.Run.RunID))
	streamTraces, _ := stream.stores.Traces.ListByRun(string(streamRes.Run.RunID))
	if len(plainTraces) != len(streamTraces) {
		t.Fatalf("trace count mismatch: plain=%d stream=%d", len(plainTraces), len(streamTraces))
	}
	for i := range plainTraces {
		if plainTraces[i].Action != streamTraces[i].Action {
			t.Fatalf("trace action %d mismatch: %s vs %s", i, plainTraces[i].Action, streamTraces[i].Action)
		}
	}
	types := sink.types()
	if len(types) == 0 || types[0] != "start" {
		t.Fatalf("stream must start with start event: %v", types)
	}
	if types[len(types)-1] != "done" {
		t.Fatalf("stream must end with done: %v", types)
	}
}

func TestConversationLoopInjectsRoleAndStyleSources(t *testing.T) {
	tl := newTestLoop(t)
	svc := &persona.Service{Store: personamemory.New(), Now: func() time.Time { return time.Unix(1700000000, 0) }}
	if _, err := svc.ImportStyleEntry("u1", persona.StyleEntry{
		StyleID: "concise", Name: "精简", Format: "一行一句", Tone: "中性", Splitting: "分行",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetStyleEntryEnabled("u1", "concise", true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ImportRoleCard("u1", persona.RoleCard{
		RoleID: "professor", Name: "严谨教授", Setting: "语言学教授", WorldBackground: "东方学城", ReplyStyle: "先结论后理由",
		StyleIDs: []string{"concise"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetRoleCardEnabled("u1", "professor", true); err != nil {
		t.Fatal(err)
	}
	tl.loop.Personas = svc
	var system string
	tl.model.ResponseFunc = func(req corectx.ChatRequest) (corectx.ChatResponse, error) {
		for _, m := range req.Messages {
			if m.Role == corectx.RoleSystem {
				system = m.Content
			}
		}
		return corectx.ChatResponse{Content: "done", Usage: corectx.UsageInfo{InputTokens: 10, OutputTokens: 5}}, nil
	}
	res, err := tl.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "hi", RoleID: "professor"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(system, "严谨教授") || !strings.Contains(system, "东方学城") || !strings.Contains(system, "Format:") {
		t.Fatalf("role/style not injected into system prompt: %q", system)
	}
	traces, _ := tl.stores.Traces.ListByRun(string(res.Run.RunID))
	found := false
	for _, tr := range traces {
		if tr.Action == "persona_resolved" && tr.Payload["roleCardId"] == "professor" {
			found = true
		}
	}
	if !found {
		t.Fatalf("persona_resolved trace missing: %+v", traces)
	}
}

func TestSuccessfulRunRecordsRequiredStages(t *testing.T) {
	tl := newTestLoop(t)
	callCount := 0
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		callCount++
		if callCount == 1 {
			return corectx.ChatResponse{
				ToolCalls: []corectx.ToolCall{{ID: "call_1", Name: "calculator", Arguments: map[string]any{"expression": "1+2"}}},
				Usage:     corectx.UsageInfo{InputTokens: 100, OutputTokens: 10},
			}, nil
		}
		return corectx.ChatResponse{Content: "done", Usage: corectx.UsageInfo{InputTokens: 100, OutputTokens: 10}}, nil
	}
	res, err := tl.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "calc"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Run.Status != run.StatusSucceeded {
		t.Fatalf("status=%s", res.Run.Status)
	}
	traces, _ := tl.stores.Traces.ListByRun(string(res.Run.RunID))
	actions := map[string]bool{}
	for _, tr := range traces {
		actions[tr.Action] = true
	}
	for _, want := range []string{"prompt_built", "model_requested", "model_responded", "tool_call_received", "tool_execution_started", "tool_execution_finished", "session_persisted", "final_response"} {
		if !actions[want] {
			t.Fatalf("missing trace action %q: %v", want, actions)
		}
	}
}

func TestModelBudgetStopsBeforeNextCall(t *testing.T) {
	tl := newTestLoop(t)
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		return corectx.ChatResponse{ToolCalls: []corectx.ToolCall{{ID: "call_1", Name: "calculator"}}}, nil
	}
	r := run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusRunning, Stage: run.StageStarted, CreatedAt: time.Now(),
		TraceID: run.NewTraceID(), MaxModelCalls: 1, MaxToolCalls: 20,
		ToolTimeout: run.Duration(time.Second),
	}
	_ = tl.stores.Runs.Create(r)
	_ = tl.sessions.AppendMessage("s1", corectx.Message{ID: "user-1", Role: corectx.RoleUser, Content: "x", CreatedAt: time.Now()})
	res, err := tl.loop.Run(context.Background(), &r, agent.NewInterruptSignal(), agent.ChatInput{Content: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Run.Status != run.StatusBudgetExceeded || res.Run.ModelCallCount != 1 {
		t.Fatalf("status=%s modelCalls=%d", res.Run.Status, res.Run.ModelCallCount)
	}
	if res.Reliability.ModelCallCount != 1 {
		t.Fatalf("terminal run result missing stats: %+v %+v", res.Usage, res.Reliability)
	}
}

func TestToolBudgetPreventsExecution(t *testing.T) {
	tl := newTestLoop(t)
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		return corectx.ChatResponse{ToolCalls: []corectx.ToolCall{
			{ID: "c1", Name: "calculator"}, {ID: "c2", Name: "calculator"},
		}}, nil
	}
	r := run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusRunning, Stage: run.StageStarted, CreatedAt: time.Now(),
		TraceID: run.NewTraceID(), MaxModelCalls: 10, MaxToolCalls: 1,
		ToolTimeout: run.Duration(time.Second),
	}
	_ = tl.stores.Runs.Create(r)
	_ = tl.sessions.AppendMessage("s1", corectx.Message{ID: "user-1", Role: corectx.RoleUser, Content: "x", CreatedAt: time.Now()})
	res, err := tl.loop.Run(context.Background(), &r, agent.NewInterruptSignal(), agent.ChatInput{Content: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Run.Status != run.StatusBudgetExceeded || len(res.Run.ToolCalls) != 0 {
		t.Fatalf("status=%s toolCalls=%d", res.Run.Status, len(res.Run.ToolCalls))
	}
}

func TestContextCompressedStageEmitted(t *testing.T) {
	tl := newTestLoop(t)
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		return corectx.ChatResponse{Content: "summary", Usage: corectx.UsageInfo{InputTokens: 100000, OutputTokens: 10}}, nil
	}
	r := run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusRunning, Stage: run.StageStarted, CreatedAt: time.Now(),
		TraceID: run.NewTraceID(), MaxModelCalls: 10, MaxToolCalls: 20,
		ToolTimeout: run.Duration(time.Second),
	}
	_ = tl.stores.Runs.Create(r)
	for i := 0; i < 10; i++ {
		_ = tl.sessions.AppendMessage("s1", corectx.Message{
			ID: "u" + string(rune('0'+i)), Role: corectx.RoleUser,
			Content: "turn", CreatedAt: time.Now(),
		})
		_ = tl.sessions.AppendMessage("s1", corectx.Message{
			ID: "a" + string(rune('0'+i)), Role: corectx.RoleAssistant,
			Content: "turn", CreatedAt: time.Now(),
		})
	}
	res, err := tl.loop.Run(context.Background(), &r, agent.NewInterruptSignal(), agent.ChatInput{Content: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	traces, _ := tl.stores.Traces.ListByRun(string(res.Run.RunID))
	found := false
	for _, tr := range traces {
		if tr.Action == "context_compressed" {
			found = true
		}
	}
	if !found {
		t.Fatalf("context_compressed trace missing")
	}
}

func TestInterruptWaitsForCurrentTool(t *testing.T) {
	tl := newTestLoop(t)
	_ = tl.reg.Register(&fakeTool{name: "slow", fn: func(ctx context.Context, _ map[string]any) tool.Result {
		select {
		case <-time.After(100 * time.Millisecond):
			return tool.Success(map[string]any{"done": true})
		case <-ctx.Done():
			return tool.Error(tool.KindTimeout, "CANCELLED", "cancelled")
		}
	}})
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		return corectx.ChatResponse{ToolCalls: []corectx.ToolCall{{ID: "c1", Name: "slow"}}}, nil
	}
	signal := agent.NewInterruptSignal()
	r := run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusRunning, Stage: run.StageStarted, CreatedAt: time.Now(),
		TraceID: run.NewTraceID(), MaxModelCalls: 10, MaxToolCalls: 20,
		ToolTimeout: run.Duration(time.Second),
	}
	_ = tl.stores.Runs.Create(r)
	_ = tl.sessions.AppendMessage("s1", corectx.Message{ID: "user-1", Role: corectx.RoleUser, Content: "x", CreatedAt: time.Now()})
	type result struct {
		res agent.RunResult
		err error
	}
	ch := make(chan result, 1)
	go func() {
		res, err := tl.loop.Run(context.Background(), &r, signal, agent.ChatInput{Content: "x"})
		ch <- result{res, err}
	}()
	time.Sleep(20 * time.Millisecond)
	signal.Interrupt()
	got := <-ch
	if got.err != nil {
		t.Fatal(got.err)
	}
	if got.res.Run.Status != run.StatusInterrupted {
		t.Fatalf("status=%s", got.res.Run.Status)
	}
	if len(got.res.Run.ToolCalls) == 0 || got.res.Run.ToolCalls[0].Status != tool.CallSucceeded {
		t.Fatalf("current tool should finish before interrupt: %+v", got.res.Run.ToolCalls)
	}
}

func TestStreamDisconnectTracesAndContinues(t *testing.T) {
	tl := newTestLoop(t)
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		return corectx.ChatResponse{Content: "done", Usage: corectx.UsageInfo{InputTokens: 10, OutputTokens: 5}}, nil
	}
	res, err := tl.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "hi", EventSink: &failingSink{}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Run.Status != run.StatusSucceeded {
		t.Fatalf("status=%s", res.Run.Status)
	}
	traces, _ := tl.stores.Traces.ListByRun(string(res.Run.RunID))
	found := false
	for _, tr := range traces {
		if tr.Action == "stream_client_disconnected" {
			found = true
		}
	}
	if !found {
		t.Fatalf("stream_client_disconnected trace missing")
	}
}

func TestCompleteTypedTraceSequence(t *testing.T) {
	tl := newTestLoop(t)
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		return corectx.ChatResponse{Content: "done", Usage: corectx.UsageInfo{InputTokens: 10, OutputTokens: 5}}, nil
	}
	res, err := tl.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	traces, _ := tl.stores.Traces.ListByRun(string(res.Run.RunID))
	got := make([]run.EventType, 0, len(traces))
	for _, tr := range traces {
		got = append(got, tr.EventType)
	}
	want := []run.EventType{
		run.EventRunStarted,
		run.EventPromptBuilt,
		run.EventModelRequested,
		run.EventModelResponded,
		run.EventSessionPersisted,
		run.EventFinalResponse,
	}
	if len(got) != len(want) {
		t.Fatalf("trace sequence mismatch: got=%v want=%v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("trace sequence mismatch at %d: got=%v want=%v", i, got, want)
		}
	}
	for i, tr := range traces {
		if tr.Step != i {
			t.Fatalf("step %d expected, got %d", i, tr.Step)
		}
	}
}

func TestToolCallTraceIncludesParsedAndPerCallEvents(t *testing.T) {
	tl := newTestLoop(t)
	callCount := 0
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		callCount++
		if callCount == 1 {
			return corectx.ChatResponse{
				ToolCalls: []corectx.ToolCall{{ID: "call_1", Name: "calculator", Arguments: map[string]any{"expression": "1+2"}}},
				Usage:     corectx.UsageInfo{InputTokens: 10, OutputTokens: 5},
			}, nil
		}
		return corectx.ChatResponse{Content: "done", Usage: corectx.UsageInfo{InputTokens: 10, OutputTokens: 5}}, nil
	}
	res, err := tl.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "calc"})
	if err != nil {
		t.Fatal(err)
	}
	traces, _ := tl.stores.Traces.ListByRun(string(res.Run.RunID))
	types := map[run.EventType]bool{}
	for _, tr := range traces {
		types[tr.EventType] = true
	}
	for _, want := range []run.EventType{
		run.EventToolCallParsed,
		run.EventToolCallReceived,
		run.EventToolExecutionStarted,
		run.EventToolExecutionFinished,
	} {
		if !types[want] {
			t.Fatalf("missing trace event %s: %v", want, types)
		}
	}
}

func TestTraceWriteFailureMarksRunFailed(t *testing.T) {
	tl := newTestLoop(t)
	tl.loop.Traces = failingTraceStore{}
	res, err := tl.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Run.Status != run.StatusFailed {
		t.Fatalf("expected failed status, got %s", res.Run.Status)
	}
}

func TestUsageAndReliabilityAggregates(t *testing.T) {
	tl := newTestLoop(t)
	callCount := 0
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		callCount++
		if callCount == 1 {
			return corectx.ChatResponse{
				ToolCalls: []corectx.ToolCall{{ID: "call_1", Name: "calculator"}},
				Usage:     corectx.UsageInfo{InputTokens: 100, OutputTokens: 10},
			}, nil
		}
		return corectx.ChatResponse{Content: "done", Usage: corectx.UsageInfo{InputTokens: 100, OutputTokens: 10}}, nil
	}
	res, err := tl.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "calc"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Usage.InputTokens != 200 || res.Usage.OutputTokens != 20 {
		t.Fatalf("usage mismatch: %+v", res.Usage)
	}
	if res.Reliability.ModelCallCount != 2 || res.Reliability.ToolSuccessCount != 1 {
		t.Fatalf("reliability mismatch: %+v", res.Reliability)
	}
}

func TestModelRequestCarriesVisibleToolsOnly(t *testing.T) {
	tl := newTestLoop(t)
	if err := tl.reg.Register(&fakeTool{name: "note", fn: func(_ context.Context, _ map[string]any) tool.Result {
		return tool.Success(map[string]any{"ok": true})
	}}); err != nil {
		t.Fatal(err)
	}
	if err := tl.reg.RegisterAlias(&fakeTool{name: "read_file", fn: func(_ context.Context, _ map[string]any) tool.Result {
		return tool.Success(map[string]any{})
	}}, tool.Definition{
		Name:        "read_file",
		Description: "legacy alias",
		InputSchema: map[string]any{"type": "object"},
		RiskLevel:   tool.RiskLow,
	}); err != nil {
		t.Fatal(err)
	}
	tl.loop.Enablement = &tool.Enablement{User: map[string][]string{"u1": {"calculator"}}}
	var got []corectx.ToolSpec
	tl.model.ResponseFunc = func(req corectx.ChatRequest) (corectx.ChatResponse, error) {
		got = req.Tools
		return corectx.ChatResponse{Content: "done", Usage: corectx.UsageInfo{InputTokens: 10, OutputTokens: 5}}, nil
	}
	if _, err := tl.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "calc"}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "calculator" {
		t.Fatalf("expected only calculator tool, got %+v", got)
	}
}

func TestToolMessageUsesModelToolCallID(t *testing.T) {
	tl := newTestLoop(t)
	callCount := 0
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		callCount++
		if callCount == 1 {
			return corectx.ChatResponse{
				ToolCalls: []corectx.ToolCall{{ID: "call_model_1", Name: "calculator", Arguments: map[string]any{"expression": "1+2"}}},
				Usage:     corectx.UsageInfo{InputTokens: 10, OutputTokens: 5},
			}, nil
		}
		return corectx.ChatResponse{Content: "done", Usage: corectx.UsageInfo{InputTokens: 10, OutputTokens: 5}}, nil
	}
	if _, err := tl.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "calc"}); err != nil {
		t.Fatal(err)
	}
	messages, err := tl.sessions.LoadMessages("s1")
	if err != nil {
		t.Fatal(err)
	}
	var assistantID, toolID string
	for _, m := range messages {
		if m.Role == corectx.RoleAssistant && len(m.ToolCalls) > 0 {
			assistantID = m.ToolCalls[0].ID
		}
		if m.Role == corectx.RoleTool {
			toolID = m.ToolCallID
		}
	}
	if assistantID != "call_model_1" || toolID != "call_model_1" {
		t.Fatalf("tool call id mismatch: assistant=%q tool=%q", assistantID, toolID)
	}
}

func TestModelMetricsRecordedPerCall(t *testing.T) {
	tl := newTestLoop(t)
	callCount := 0
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		callCount++
		if callCount == 1 {
			return corectx.ChatResponse{
				ToolCalls:    []corectx.ToolCall{{ID: "call_1", Name: "calculator", Arguments: map[string]any{"expression": "1+2"}}},
				FinishReason: "tool_calls",
				Usage:        corectx.UsageInfo{InputTokens: 10, OutputTokens: 5},
			}, nil
		}
		return corectx.ChatResponse{
			Content:      "done",
			FinishReason: "stop",
			Usage:        corectx.UsageInfo{InputTokens: 20, OutputTokens: 8},
		}, nil
	}
	res, err := tl.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "calc"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.ModelMetrics) != 2 || len(res.Run.ModelMetrics) != 2 {
		t.Fatalf("expected two model metrics, got %+v", res.ModelMetrics)
	}
	if res.ModelMetrics[0].InputTokens != 10 || res.ModelMetrics[0].FinishReason != "tool_calls" {
		t.Fatalf("unexpected first metric: %+v", res.ModelMetrics[0])
	}
	if res.ModelMetrics[1].OutputTokens != 8 || res.ModelMetrics[1].FinishReason != "stop" {
		t.Fatalf("unexpected second metric: %+v", res.ModelMetrics[1])
	}
}

func TestModelFailureEmitsModelFailedTrace(t *testing.T) {
	tl := newTestLoop(t)
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		return corectx.ChatResponse{}, errors.New("boom")
	}
	res, err := tl.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Run.Status != run.StatusFailed {
		t.Fatalf("status=%s", res.Run.Status)
	}
	if len(res.ModelMetrics) != 1 || !strings.Contains(res.ModelMetrics[0].Error, "boom") {
		t.Fatalf("expected failed model metric, got %+v", res.ModelMetrics)
	}
	if _, err := tl.sessions.LoadMessages("s1"); err != nil {
		t.Fatalf("session history must remain loadable: %v", err)
	}
	traces, _ := tl.stores.Traces.ListByRun(string(res.Run.RunID))
	failedIdx := -1
	runFailedIdx := -1
	for i, tr := range traces {
		if tr.EventType == run.EventModelFailed {
			failedIdx = i
		}
		if tr.EventType == run.EventRunFailed {
			runFailedIdx = i
		}
	}
	if failedIdx < 0 || runFailedIdx < 0 || failedIdx >= runFailedIdx {
		t.Fatalf("expected model_failed before run_failed: %+v", traces)
	}
}

func TestOpenAIClientRunsThroughConversationLoop(t *testing.T) {
	calls := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			_, _ = fmt.Fprint(w, `{"choices":[{"message":{"tool_calls":[{"id":"call_1","type":"function","function":{"name":"calculator","arguments":"{\"expression\":\"1+2\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":20,"completion_tokens":8}}`)
	}))
	defer ts.Close()
	oc, err := openaimodel.NewClient(openaimodel.Config{BaseURL: ts.URL + "/v1", Model: "m", Timeout: "2s"})
	if err != nil {
		t.Fatal(err)
	}
	stores := memory.New()
	sessions := sessionmem.New()
	if err := sessions.Create(corectx.Session{SessionID: "s1", UserID: "u1", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	reg := tool.NewRegistry()
	if err := reg.Register(&fakeTool{name: "calculator", fn: func(_ context.Context, _ map[string]any) tool.Result {
		return tool.Success(map[string]any{"value": 3})
	}}); err != nil {
		t.Fatal(err)
	}
	d := dispatcher.New(reg, stores.Approvals, stores.Traces)
	d.PollInterval = time.Millisecond
	loop := &agent.ConversationLoop{
		Model:        oc,
		Prompt:       defaultprompt.New(),
		Dispatcher:   d,
		Tools:        reg,
		Sessions:     sessions,
		Runs:         stores.Runs,
		Traces:       stores.Traces,
		Executions:   stores.Executions,
		Checkpoints:  defaultcompress.NewMemoryCheckpointStore(),
		Compressor:   defaultcompress.New(),
		Policy:       corectx.DefaultCompressionPolicy(),
		MemoryWriter: nil,
	}
	r := run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusRunning, Stage: run.StageStarted, CreatedAt: time.Now(),
		StartedAt: time.Now(), TraceID: run.NewTraceID(),
		MaxModelCalls: 10, MaxToolCalls: 20, ToolTimeout: run.Duration(time.Second),
	}
	if err := stores.Runs.Create(r); err != nil {
		t.Fatal(err)
	}
	if err := sessions.AppendMessage("s1", corectx.Message{ID: "user-1", Role: corectx.RoleUser, Content: "calc", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	res, err := loop.Run(context.Background(), &r, agent.NewInterruptSignal(), agent.ChatInput{Content: "calc"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Run.Status != run.StatusSucceeded || res.Run.ModelCallCount != 2 || res.Run.ToolSuccessCount != 1 {
		t.Fatalf("unexpected run result: %+v", res.Run)
	}
	if res.FinalMessage.Content != "done" || len(res.ModelMetrics) != 2 {
		t.Fatalf("unexpected final/meta: %+v", res)
	}
	if calls != 2 {
		t.Fatalf("expected two model calls, got %d", calls)
	}
}

func TestDeniedCountedSeparately(t *testing.T) {
	tl := newTestLoop(t)
	tl.loop.Dispatcher = denyDispatcher{}
	callCount := 0
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		callCount++
		if callCount == 1 {
			return corectx.ChatResponse{
				ToolCalls: []corectx.ToolCall{{ID: "call_1", Name: "calculator"}},
				Usage:     corectx.UsageInfo{InputTokens: 10, OutputTokens: 5},
			}, nil
		}
		return corectx.ChatResponse{
			Content: "done",
			Usage:   corectx.UsageInfo{InputTokens: 10, OutputTokens: 5},
		}, nil
	}
	res, err := tl.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "calc"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Reliability.ToolDeniedCount != 1 || res.Reliability.ToolFailureCount != 0 || res.Reliability.ToolSuccessCount != 0 {
		t.Fatalf("denied should be counted separately: %+v", res.Reliability)
	}
}

func TestModelLatencyMetrics(t *testing.T) {
	tl := newTestLoop(t)
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		return corectx.ChatResponse{Content: "done", Usage: corectx.UsageInfo{InputTokens: 10, OutputTokens: 5}}, nil
	}
	res, err := tl.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	traces, _ := tl.stores.Traces.ListByRun(string(res.Run.RunID))
	for _, tr := range traces {
		if tr.EventType == run.EventModelResponded {
			if tr.Payload["firstTokenLatencyMs"] == nil || tr.Payload["totalLatencyMs"] == nil {
				t.Fatalf("latency metrics missing: %+v", tr.Payload)
			}
		}
	}
}

func TestEveryTraceEmittedToSSE(t *testing.T) {
	tl := newTestLoop(t)
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		return corectx.ChatResponse{Content: "done", Usage: corectx.UsageInfo{InputTokens: 10, OutputTokens: 5}}, nil
	}
	sink := &recordingSink{}
	res, err := tl.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "hi", EventSink: sink})
	if err != nil {
		t.Fatal(err)
	}
	traces, _ := tl.stores.Traces.ListByRun(string(res.Run.RunID))
	traceEvents := 0
	for _, ev := range sink.events {
		if ev.Type == agent.EventTrace {
			traceEvents++
		}
	}
	if traceEvents != len(traces) {
		t.Fatalf("expected %d trace SSE events, got %d", len(traces), traceEvents)
	}
}

func TestInterruptedBeforeDispatchRecordsUnfinishedExecution(t *testing.T) {
	tl := newTestLoop(t)
	signal := agent.NewInterruptSignal()
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		signal.Interrupt()
		return corectx.ChatResponse{
			ToolCalls: []corectx.ToolCall{{ID: "call_1", Name: "calculator", Arguments: map[string]any{"expression": "1+2"}}},
			Usage:     corectx.UsageInfo{InputTokens: 10, OutputTokens: 5},
		}, nil
	}
	res, err := tl.startRun(t, signal, agent.ChatInput{Content: "calc"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Run.Status != run.StatusInterrupted {
		t.Fatalf("expected interrupted, got %s", res.Run.Status)
	}
	records, _ := tl.stores.Executions.FindByRun(string(res.Run.RunID))
	if len(records) != 1 || records[0].Status != tool.ResultUnfinished || !records[0].FinishedAt.IsZero() {
		t.Fatalf("unfinished execution record missing: %+v", records)
	}
}

func TestInvalidToolCallParsedFailure(t *testing.T) {
	tl := newTestLoop(t)
	tl.model.ResponseFunc = func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		return corectx.ChatResponse{
			ToolCalls: []corectx.ToolCall{{ID: "call_1", Name: ""}},
			Usage:     corectx.UsageInfo{InputTokens: 10, OutputTokens: 5},
		}, nil
	}
	res, err := tl.startRun(t, agent.NewInterruptSignal(), agent.ChatInput{Content: "calc"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Run.Status != run.StatusFailed {
		t.Fatalf("expected failed, got %s", res.Run.Status)
	}
	traces, _ := tl.stores.Traces.ListByRun(string(res.Run.RunID))
	found := false
	for _, tr := range traces {
		if tr.EventType == run.EventToolCallParsed && tr.Payload["valid"] == false {
			found = true
		}
	}
	if !found {
		t.Fatalf("invalid tool call parse trace missing: %+v", traces)
	}
}

type failingTraceStore struct{}

func (failingTraceStore) Append(run.Trace) error                         { return errors.New("trace write failed") }
func (failingTraceStore) ListAll(...run.TraceQuery) ([]run.Trace, error) { return nil, nil }
func (failingTraceStore) ListByRun(string, ...run.TraceQuery) ([]run.Trace, error) {
	return nil, nil
}
func (failingTraceStore) ListBySession(string, ...run.TraceQuery) ([]run.Trace, error) {
	return nil, nil
}
func (failingTraceStore) Get(string) (run.Trace, error) { return run.Trace{}, errors.New("not found") }

type denyDispatcher struct{}

func (denyDispatcher) Dispatch(context.Context, tool.Request) tool.Response {
	return tool.Response{Calls: []tool.Call{{
		CallID:   "call_1",
		ToolName: "calculator",
		Status:   tool.CallFailed,
		Result:   tool.Denied("DENIED", "denied"),
	}}}
}

type fakeTool struct {
	name string
	fn   func(ctx context.Context, input map[string]any) tool.Result
}

func (f *fakeTool) Name() string { return f.name }
func (f *fakeTool) Risk() tool.RiskLevel {
	return tool.RiskLow
}
func (f *fakeTool) Definition() tool.Definition {
	return tool.Definition{Name: f.name, Description: "fake", InputSchema: map[string]any{"type": "object"}, RiskLevel: tool.RiskLow}
}
func (f *fakeTool) Run(ctx context.Context, input map[string]any) tool.Result {
	if f.fn != nil {
		return f.fn(ctx, input)
	}
	return tool.Success(map[string]any{})
}
