package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	artifactmemory "numen/internal/adapter/artifact/memory"
	defaultcompress "numen/internal/adapter/compression/default"
	"numen/internal/adapter/http"
	fakemodel "numen/internal/adapter/model/fake"
	defaultprompt "numen/internal/adapter/prompt/default"
	sessionmemory "numen/internal/adapter/session/memory"
	"numen/internal/adapter/store/memory"
	"numen/internal/adapter/tool/dispatcher"
	filetool "numen/internal/adapter/tool/file"
	"numen/internal/core/agent"
	"numen/internal/core/artifact"
	corectx "numen/internal/core/context"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
)

type echoTool struct{}

func (echoTool) Name() string { return "echo" }

func (echoTool) Risk() tool.RiskLevel { return tool.RiskLow }

func (echoTool) Definition() tool.Definition {
	return tool.Definition{
		Name:        "echo",
		Description: "echo tool",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		RiskLevel:   tool.RiskLow,
	}
}

func (echoTool) Run(context.Context, map[string]any) tool.Result {
	return tool.Success(map[string]any{"echo": true})
}

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	ts, _ := newTestServerWithStore(t)
	return ts
}

func newTestServerWithStore(t *testing.T) (*httptest.Server, artifact.Store) {
	t.Helper()
	m := memory.New()
	arts := artifactmemory.NewStore()
	policy := sandbox.DefaultPolicy(t.TempDir())
	reg := tool.NewRegistry()
	if err := reg.Register(echoTool{}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(&filetool.FileReadToolHandler{Policy: policy, Traces: m.Traces}); err != nil {
		t.Fatal(err)
	}
	if err := reg.RegisterAlias(&filetool.FileReadToolHandler{Policy: policy, Traces: m.Traces}, tool.Definition{
		Name:        "read_file",
		Description: "backward-compatible alias",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{"type": "string"},
			},
			"required": []any{"path"},
		},
		RiskLevel: tool.RiskLow,
	}); err != nil {
		t.Fatal(err)
	}
	d := dispatcher.New(reg, m.Approvals, m.Traces)
	d.PollInterval = time.Millisecond
	d.Executions = m.Executions
	d.Artifacts = arts
	svc := run.NewService(m.Runs, m.Traces, m.Approvals, d)
	sessions := sessionmemory.New()
	model := fakemodel.New()
	loop := &agent.ConversationLoop{
		Model:        model,
		Prompt:       defaultprompt.New(),
		Dispatcher:   d,
		Sessions:     sessions,
		Runs:         m.Runs,
		Traces:       m.Traces,
		Executions:   m.Executions,
		Checkpoints:  defaultcompress.NewMemoryCheckpointStore(),
		Compressor:   defaultcompress.New(),
		Policy:       corectx.DefaultCompressionPolicy(),
		MemoryWriter: nil,
	}
	rt := &agent.DefaultRuntime{Loop: loop, Runs: m.Runs, Traces: m.Traces, Sessions: sessions}
	srv := httpapi.New("127.0.0.1:0", &httpapi.App{
		Runs:       svc,
		Traces:     m.Traces,
		Approvals:  m.Approvals,
		Executions: m.Executions,
		Artifacts:  arts,
		Registry:   reg,
		Mode:       "memory",
		Sessions:   sessions,
		Runtime:    rt,
	})
	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)
	return ts, arts
}

func postJSON(t *testing.T, url string, body any) (*http.Response, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return resp, out
}

func TestStartValidRun(t *testing.T) {
	ts := newTestServer(t)
	resp, out := postJSON(t, ts.URL+"/v1/runs", map[string]any{
		"sessionId": "s1",
		"userId":    "u1",
		"roleId":    "default",
		"tools":     []map[string]any{{"name": "echo", "input": map[string]any{}}},
	})
	if resp.StatusCode != http.StatusCreated || out["ok"] != true {
		t.Fatalf("unexpected response: %d %+v", resp.StatusCode, out)
	}
	data := out["data"].(map[string]any)
	if data["runId"] == "" {
		t.Fatal("runId missing")
	}
}

func TestStartUnknownToolRejected(t *testing.T) {
	ts := newTestServer(t)
	resp, out := postJSON(t, ts.URL+"/v1/runs", map[string]any{
		"sessionId": "s1",
		"userId":    "u1",
		"roleId":    "default",
		"tools":     []map[string]any{{"name": "nope", "input": map[string]any{}}},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
	errBody := out["error"].(map[string]any)
	if errBody["code"] != "UNKNOWN_TOOL" {
		t.Fatalf("unexpected error: %+v", errBody)
	}
}

func TestStartInvalidToolInputRejected(t *testing.T) {
	ts := newTestServer(t)
	resp, out := postJSON(t, ts.URL+"/v1/runs", map[string]any{
		"sessionId": "s1",
		"userId":    "u1",
		"roleId":    "default",
		"tools":     []map[string]any{{"name": "read_file", "input": map[string]any{}}},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
	errBody := out["error"].(map[string]any)
	if errBody["code"] != "INVALID_TOOL_INPUT" {
		t.Fatalf("unexpected error: %+v", errBody)
	}
}

func TestStartMissingContextRejected(t *testing.T) {
	ts := newTestServer(t)
	resp, out := postJSON(t, ts.URL+"/v1/runs", map[string]any{"userId": "u1"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
	errBody := out["error"].(map[string]any)
	if errBody["code"] != "CONTEXT_REQUIRED" {
		t.Fatalf("unexpected error: %+v", errBody)
	}
}
