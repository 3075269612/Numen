package store_test

import (
	"context"
	"testing"
	"time"

	"numen/internal/adapter/store"
	"numen/internal/adapter/store/file"
	"numen/internal/adapter/store/memory"
	"numen/internal/adapter/tool/dispatcher"
	"numen/internal/core/run"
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

func TestExecutionStoreQuerySemanticsMatch(t *testing.T) {
	now := time.Now()
	records := []tool.ToolExecutionRecord{
		{
			RecordID: "rec_1", RunID: "r1", SessionID: "s1", UserID: "u1",
			CallID: "c1", ToolName: "calculator", Status: tool.ResultSuccess,
			Code: "", ResultSummary: "ok", TraceID: "t1", StartedAt: now, FinishedAt: now,
		},
		{
			RecordID: "rec_2", RunID: "r1", SessionID: "s1", UserID: "u1",
			CallID: "c2", ToolName: "file_read", Status: tool.ResultError,
			Code: "UNKNOWN_TOOL", ResultSummary: "failed", TraceID: "t2", StartedAt: now, FinishedAt: now,
		},
		{
			RecordID: "rec_3", RunID: "r2", SessionID: "s2", UserID: "u2",
			CallID: "c3", ToolName: "calculator", Status: tool.ResultSuccess,
			Code: "", ResultSummary: "ok", TraceID: "t3", StartedAt: now, FinishedAt: now,
		},
	}
	seed := func(s tool.ToolExecutionStore) error {
		for _, r := range records {
			if err := s.Record(r); err != nil {
				return err
			}
		}
		return nil
	}

	m := memory.New()
	if err := seed(m.Executions); err != nil {
		t.Fatal(err)
	}
	f, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := seed(f.Executions); err != nil {
		t.Fatal(err)
	}

	compare := func(name string, mem, flt []tool.ToolExecutionRecord) {
		t.Helper()
		if len(mem) != len(flt) {
			t.Fatalf("%s mismatch: memory=%d file=%d", name, len(mem), len(flt))
		}
		for i := range mem {
			if mem[i].RecordID != flt[i].RecordID || mem[i].Status != flt[i].Status || mem[i].Code != flt[i].Code {
				t.Fatalf("%s record mismatch: %+v vs %+v", name, mem[i], flt[i])
			}
		}
	}

	memRun, _ := m.Executions.FindByRun("r1")
	fileRun, _ := f.Executions.FindByRun("r1")
	compare("FindByRun", memRun, fileRun)
	memSess, _ := m.Executions.FindBySession("s1")
	fileSess, _ := f.Executions.FindBySession("s1")
	compare("FindBySession", memSess, fileSess)
	memTool, _ := m.Executions.FindByTool("calculator")
	fileTool, _ := f.Executions.FindByTool("calculator")
	compare("FindByTool", memTool, fileTool)
	memCall, _ := m.Executions.FindByCall("c2")
	fileCall, _ := f.Executions.FindByCall("c2")
	compare("FindByCall", []tool.ToolExecutionRecord{memCall}, []tool.ToolExecutionRecord{fileCall})
}
