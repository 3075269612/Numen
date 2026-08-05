package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	defaultcompress "numen/internal/adapter/compression/default"
	deterministicmodel "numen/internal/adapter/model/deterministic"
	defaultprompt "numen/internal/adapter/prompt/default"
	sessionmemory "numen/internal/adapter/session/memory"
	reviewadapter "numen/internal/adapter/skill/review"
	"numen/internal/adapter/store/memory"
	"numen/internal/adapter/tool/dispatcher"
	"numen/internal/core/agent"
	corectx "numen/internal/core/context"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

func newChatTestServer(t *testing.T) (*httptest.Server, *memory.Stores) {
	t.Helper()
	st := memory.New()
	sessions := sessionmemory.New()
	if err := sessions.Create(corectx.Session{SessionID: "s1", UserID: "u1", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	_ = sessions.Create(corectx.Session{SessionID: "admin", UserID: "admin", CreatedAt: time.Now()})
	_ = sessions.Create(corectx.Session{SessionID: "alice", UserID: "alice", CreatedAt: time.Now()})
	reg := tool.NewRegistry()
	if err := reg.Register(&fakeTool{name: "calculator"}); err != nil {
		t.Fatal(err)
	}
	d := dispatcher.New(reg, st.Approvals, st.Traces)
	d.PollInterval = time.Millisecond
	model := deterministicmodel.New()
	loop := &agent.ConversationLoop{
		Model:        model,
		Prompt:       defaultprompt.New(),
		Dispatcher:   d,
		Tools:        reg,
		Sessions:     sessions,
		Runs:         st.Runs,
		Traces:       st.Traces,
		Executions:   st.Executions,
		Checkpoints:  defaultcompress.NewMemoryCheckpointStore(),
		Compressor:   defaultcompress.New(),
		Policy:       corectx.DefaultCompressionPolicy(),
		MemoryWriter: nil,
	}
	rt := &agent.DefaultRuntime{Loop: loop, Runs: st.Runs, Traces: st.Traces, Sessions: sessions}
	srv := New("127.0.0.1:0", &App{
		Runtime:    rt,
		Runs:       run.NewService(st.Runs, st.Traces, st.Approvals, d),
		Traces:     st.Traces,
		Approvals:  st.Approvals,
		Executions: st.Executions,
		Sessions:   sessions,
		Applier:    reviewadapter.New(nil, nil),
		Mode:       "memory",
	})
	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)
	return ts, st
}

func TestChatEndpointReturnsRun(t *testing.T) {
	ts, _ := newChatTestServer(t)
	body, _ := json.Marshal(map[string]any{
		"sessionId": "s1", "userId": "u1", "roleId": "default", "content": "hello",
		"maxModelCalls": 5, "maxToolCalls": 5,
	})
	resp, err := http.Post(ts.URL+"/v1/chat", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("unexpected response: %d %+v", resp.StatusCode, out)
	}
	data := out["data"].(map[string]any)
	if data["status"] != "succeeded" || data["stage"] != "final_response" {
		t.Fatalf("unexpected run data: %+v", data)
	}
	if data["maxModelCalls"] != float64(5) || data["maxToolCalls"] != float64(5) {
		t.Fatalf("budget fields missing: %+v", data)
	}
	if data["finalMessage"] == nil {
		t.Fatalf("finalMessage missing: %+v", data)
	}
	if data["usage"] == nil || data["reliability"] == nil {
		t.Fatalf("usage/reliability missing: %+v", data)
	}
	if data["modelMetrics"] == nil {
		t.Fatalf("modelMetrics missing: %+v", data)
	}
	if _, ok := data["reliability"].(map[string]any)["runDuration"].(string); !ok {
		t.Fatalf("runDuration should be a string: %+v", data["reliability"])
	}
}

func TestChatRejectsActiveSession(t *testing.T) {
	ts, st := newChatTestServer(t)
	_ = st.Runs.Create(run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusRunning, Stage: run.StageStarted,
		CreatedAt: time.Now(), StartedAt: time.Now(), TraceID: run.NewTraceID(),
		MaxModelCalls: 10, MaxToolCalls: 20,
	})
	body, _ := json.Marshal(map[string]any{"sessionId": "s1", "userId": "u1", "roleId": "default", "content": "hello"})
	resp, err := http.Post(ts.URL+"/v1/chat", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409, got %d %+v", resp.StatusCode, out)
	}
	errBody := out["error"].(map[string]any)
	if errBody["code"] != agent.CodeRunActiveConflict {
		t.Fatalf("unexpected error: %+v", errBody)
	}
}

func TestResumeEndpointCreatesRun(t *testing.T) {
	ts, st := newChatTestServer(t)
	original := run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusInterrupted, Stage: run.StageInterrupted,
		CreatedAt: time.Now(), StartedAt: time.Now(), TraceID: run.NewTraceID(),
		MaxModelCalls: 10, MaxToolCalls: 20,
		ToolCalls: []tool.Call{{CallID: "call_unfinished", ToolName: "calculator", Status: tool.CallUnfinished}},
	}
	if err := st.Runs.Create(original); err != nil {
		t.Fatal(err)
	}
	assistant, _ := json.Marshal(corectx.Message{
		ID: "assistant-1", Role: corectx.RoleAssistant,
		ToolCalls: []corectx.ToolCall{{ID: "call_unfinished", Name: "calculator"}},
		CreatedAt: time.Now(),
	})
	resp, err := http.Post(ts.URL+"/v1/sessions/s1/messages?userId=u1", "application/json", bytes.NewReader(assistant))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	resp, err = http.Post(ts.URL+"/v1/runs/"+string(original.RunID)+"/resume?userId=u1&sessionId=s1&roleId=default", "application/json", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d %+v", resp.StatusCode, out)
	}
	data := out["data"].(map[string]any)
	if data["resumedFromRunId"] != string(original.RunID) {
		t.Fatalf("resumedFromRunId missing: %+v", data)
	}
}

func TestStatusShowsStageAndBudget(t *testing.T) {
	ts, _ := newChatTestServer(t)
	body, _ := json.Marshal(map[string]any{
		"sessionId": "s1", "userId": "u1", "roleId": "default", "content": "hello",
		"maxModelCalls": 5, "maxToolCalls": 7,
	})
	resp, err := http.Post(ts.URL+"/v1/chat", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var chatOut map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&chatOut); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	runID := chatOut["data"].(map[string]any)["runId"].(string)
	resp, err = http.Get(ts.URL + "/v1/runs/" + runID + "?userId=u1&sessionId=s1&roleId=default")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	data := out["data"].(map[string]any)
	if data["stage"] != "final_response" || data["maxModelCalls"] != float64(5) || data["maxToolCalls"] != float64(7) {
		t.Fatalf("stage/budget missing: %+v", data)
	}
	if data["modelMetrics"] == nil {
		t.Fatalf("run status modelMetrics missing: %+v", data)
	}
}

func TestInterruptEndpointMarksRunInterrupted(t *testing.T) {
	ts, st := newChatTestServer(t)
	active := run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusRunning, Stage: run.StageStarted,
		CreatedAt: time.Now(), StartedAt: time.Now(), TraceID: run.NewTraceID(),
		MaxModelCalls: 10, MaxToolCalls: 20,
	}
	if err := st.Runs.Create(active); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(ts.URL+"/v1/runs/"+string(active.RunID)+"/interrupt?userId=u1&sessionId=s1&roleId=default", "application/json", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d %+v", resp.StatusCode, out)
	}
	data := out["data"].(map[string]any)
	if data["status"] != "interrupted" {
		t.Fatalf("expected interrupted, got %+v", data)
	}
}

type fakeTool struct {
	name string
}

func (f *fakeTool) Name() string { return f.name }
func (f *fakeTool) Risk() tool.RiskLevel {
	return tool.RiskLow
}
func (f *fakeTool) Definition() tool.Definition {
	return tool.Definition{Name: f.name, Description: "fake", InputSchema: map[string]any{"type": "object"}, RiskLevel: tool.RiskLow}
}
func (f *fakeTool) Run(context.Context, map[string]any) tool.Result {
	return tool.Success(map[string]any{"value": 3})
}
