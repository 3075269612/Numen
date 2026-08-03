package store_test

import (
	"context"
	"testing"
	"time"

	"numen/internal/adapter/store"
	"numen/internal/adapter/tool/dispatcher"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

type echoTool struct{}

func (echoTool) Name() string { return "echo" }

func (echoTool) Risk() tool.RiskLevel { return tool.RiskLow }

func (echoTool) Run(context.Context, map[string]any) tool.Result {
	return tool.Success(map[string]any{"echo": true})
}

func TestFullFlowMemoryAndFile(t *testing.T) {
	for _, mode := range []string{"memory", "file"} {
		t.Run(mode, func(t *testing.T) {
			dataDir := ""
			if mode == "file" {
				dataDir = t.TempDir()
			}
			st, err := store.New(mode, dataDir)
			if err != nil {
				t.Fatal(err)
			}
			reg := tool.NewRegistry()
			if err := reg.Register(echoTool{}); err != nil {
				t.Fatal(err)
			}
			d := dispatcher.New(reg, st.Approvals, st.Traces)
			d.PollInterval = time.Millisecond
			svc := run.NewService(st.Runs, st.Traces, st.Approvals, d)

			r, err := svc.Start(context.Background(), "s1", "u1", 0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				cur, _ := svc.Status(r.RunID)
				if cur.Status == run.StatusSucceeded {
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
			cur, _ := svc.Status(r.RunID)
			if cur.Status != run.StatusSucceeded {
				t.Fatalf("run did not succeed: %s", cur.Status)
			}
			if mode == "file" {
				st2, err := store.New(mode, dataDir)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := st2.Runs.Get(r.RunID); err != nil {
					t.Fatalf("run not recovered after restart: %v", err)
				}
			}
		})
	}
}
