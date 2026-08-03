package agent_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	defaultcompress "numen/internal/adapter/compression/default"
	fakemodel "numen/internal/adapter/model/fake"
	defaultprompt "numen/internal/adapter/prompt/default"
	sessionmem "numen/internal/adapter/session/memory"
	"numen/internal/adapter/store/memory"
	"numen/internal/adapter/tool/dispatcher"
	"numen/internal/core/agent"
	corectx "numen/internal/core/context"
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
			Sessions:     sessions,
			Runs:         stores.Runs,
			Traces:       stores.Traces,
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
