package run_test

import (
	"context"
	"testing"
	"time"

	"numen/internal/adapter/store/memory"
	"numen/internal/adapter/tool/dispatcher"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

type fakeTool struct {
	name string
	risk tool.RiskLevel
	fn   func(ctx context.Context, input map[string]any) tool.Result
}

func (f *fakeTool) Name() string { return f.name }

func (f *fakeTool) Risk() tool.RiskLevel { return f.risk }

func (f *fakeTool) Definition() tool.Definition {
	risk := f.risk
	if risk == "" {
		risk = tool.RiskLow
	}
	return tool.Definition{
		Name:        f.name,
		Description: "fake tool",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		RiskLevel:   risk,
	}
}

func (f *fakeTool) Run(ctx context.Context, input map[string]any) tool.Result {
	if f.fn != nil {
		return f.fn(ctx, input)
	}
	return tool.Success(map[string]any{"tool": f.name})
}

func sleepTool(name string, d time.Duration) *fakeTool {
	return &fakeTool{name: name, risk: tool.RiskLow, fn: func(ctx context.Context, _ map[string]any) tool.Result {
		select {
		case <-time.After(d):
			return tool.Success(map[string]any{"tool": name})
		case <-ctx.Done():
			return tool.Error(tool.KindTimeout, "TOOL_TIMEOUT", "context done")
		}
	}}
}

func newTestService(t *testing.T) (*run.Service, *memory.Stores) {
	t.Helper()
	m := memory.New()
	reg := tool.NewRegistry()
	if err := reg.Register(&fakeTool{name: "echo", risk: tool.RiskLow}); err != nil {
		t.Fatal(err)
	}
	return run.NewService(m.Runs, m.Traces, m.Approvals, newDispatcher(reg, m)), m
}

func newDispatcher(reg *tool.Registry, m *memory.Stores) tool.Dispatcher {
	d := dispatcher.New(reg, m.Approvals, m.Traces)
	d.PollInterval = time.Millisecond
	return d
}

func waitStatus(t *testing.T, svc *run.Service, id run.ID, want run.Status) run.Run {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r, err := svc.Status(id)
		if err == nil && r.Status == want {
			return r
		}
		time.Sleep(5 * time.Millisecond)
	}
	cur, _ := svc.Status(id)
	t.Fatalf("run %s never reached %s (last=%s)", id, want, cur.Status)
	return cur
}

func waitTraceEvent(t *testing.T, traces run.TraceStore, runID string, want run.EventType) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		all, err := traces.ListByRun(runID)
		if err == nil {
			for _, tr := range all {
				if tr.EventType == want {
					return
				}
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("run %s never emitted trace event %s", runID, want)
}
