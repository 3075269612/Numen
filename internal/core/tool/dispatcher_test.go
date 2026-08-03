package tool_test

import (
	"context"
	"testing"
	"time"

	"numen/internal/adapter/store/memory"
	"numen/internal/adapter/tool/dispatcher"
	"numen/internal/core/tool"
)

type localTool struct {
	name string
	risk tool.RiskLevel
	fn   func(ctx context.Context) tool.Result
}

func (l *localTool) Name() string { return l.name }

func (l *localTool) Risk() tool.RiskLevel { return l.risk }

func (l *localTool) Definition() tool.Definition {
	risk := l.risk
	if risk == "" {
		risk = tool.RiskLow
	}
	return tool.Definition{
		Name:        l.name,
		Description: "test tool",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		RiskLevel:   risk,
	}
}

func (l *localTool) Run(ctx context.Context, _ map[string]any) tool.Result {
	if l.fn != nil {
		return l.fn(ctx)
	}
	return tool.Success(map[string]any{"tool": l.name})
}

func TestDispatchContinuesOnFailure(t *testing.T) {
	m := memory.New()
	reg := tool.NewRegistry()
	_ = reg.Register(&localTool{name: "ok", risk: tool.RiskLow})
	_ = reg.Register(&localTool{name: "panic", risk: tool.RiskLow, fn: func(context.Context) tool.Result { panic("boom") }})
	_ = reg.Register(&localTool{name: "bad", risk: tool.RiskLow, fn: func(context.Context) tool.Result {
		return tool.Error(tool.KindToolError, "BAD", "bad tool")
	}})
	_ = reg.Register(&localTool{name: "slow", risk: tool.RiskLow, fn: func(ctx context.Context) tool.Result {
		select {
		case <-time.After(500 * time.Millisecond):
			return tool.Success(map[string]any{"tool": "slow"})
		case <-ctx.Done():
			return tool.Error(tool.KindTimeout, "TOOL_TIMEOUT", "timeout")
		}
	}})
	d := dispatcher.New(reg, m.Approvals, m.Traces)
	d.PollInterval = time.Millisecond

	resp := d.Dispatch(context.Background(), tool.Request{
		RunID:       "r1",
		SessionID:   "s1",
		UserID:      "u1",
		ToolTimeout: 30 * time.Millisecond,
		Calls: []tool.Call{
			{CallID: "c1", ToolName: "ok"},
			{CallID: "c2", ToolName: "panic"},
			{CallID: "c3", ToolName: "bad"},
			{CallID: "c4", ToolName: "slow"},
		},
	})

	byID := map[string]tool.Call{}
	for _, c := range resp.Calls {
		byID[c.CallID] = c
	}
	if byID["c1"].Result.Kind != "success" {
		t.Fatalf("ok failed: %+v", byID["c1"].Result)
	}
	if byID["c2"].Result.ErrorKind != tool.KindCrash {
		t.Fatalf("panic should map to crash: %+v", byID["c2"].Result)
	}
	if byID["c3"].Result.ErrorKind != tool.KindToolError {
		t.Fatalf("bad should stay tool_error: %+v", byID["c3"].Result)
	}
	if byID["c4"].Result.ErrorKind != tool.KindTimeout {
		t.Fatalf("slow should time out: %+v", byID["c4"].Result)
	}
}
