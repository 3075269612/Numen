package run_test

import (
	"context"
	"testing"
	"time"

	"numen/internal/core/run"
	"numen/internal/core/tool"
)

func TestFailureIsolationRunCompletes(t *testing.T) {
	svc, m := newTestService(t)
	reg := tool.NewRegistry()
	for i := 1; i <= 5; i++ {
		_ = reg.Register(&fakeTool{name: "echo" + string(rune('0'+i))})
	}
	_ = reg.Register(&fakeTool{name: "boom", fn: func(ctx context.Context, _ map[string]any) tool.Result {
		panic("boom")
	}})
	_ = reg.Register(&fakeTool{name: "bad", fn: func(ctx context.Context, _ map[string]any) tool.Result {
		return tool.Error(tool.KindToolError, "BAD", "bad tool")
	}})
	svc.Dispatcher = newDispatcher(reg, m)

	calls := []tool.Call{{ToolName: "boom"}}
	for i := 1; i <= 5; i++ {
		calls = append(calls, tool.Call{ToolName: "echo" + string(rune('0'+i))})
	}
	calls = append(calls, tool.Call{ToolName: "bad"})

	r, err := svc.Start(context.Background(), "s1", "u1", 0, time.Second, calls)
	if err != nil {
		t.Fatal(err)
	}
	done := waitStatus(t, svc, r.RunID, run.StatusFailed)

	var okCount, crashCount, errCount int
	for _, c := range done.ToolCalls {
		switch c.Result.ErrorKind {
		case tool.KindCrash:
			crashCount++
		case tool.KindToolError:
			errCount++
		default:
			if c.Result.Kind == "success" {
				okCount++
			}
		}
	}
	if okCount != 5 || crashCount != 1 || errCount != 1 {
		t.Fatalf("unexpected outcome: ok=%d crash=%d toolErr=%d", okCount, crashCount, errCount)
	}
}
