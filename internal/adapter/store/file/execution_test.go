package file_test

import (
	"testing"
	"time"

	"numen/internal/adapter/store/file"
	"numen/internal/core/tool"
)

func TestFileExecutionStoreCRUDAndRecovery(t *testing.T) {
	root := t.TempDir()
	st, err := file.New(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	rec := tool.ToolExecutionRecord{
		RecordID:      "rec_1",
		RunID:         "r1",
		SessionID:     "s1",
		UserID:        "u1",
		CallID:        "c1",
		ToolName:      "calculator",
		Status:        tool.ResultError,
		Code:          "UNKNOWN_TOOL",
		ResultSummary: "failed",
		TraceID:       "trace_1",
		StartedAt:     now,
		FinishedAt:    now,
	}
	if err := st.Executions.Record(rec); err != nil {
		t.Fatal(err)
	}
	byRun, err := st.Executions.FindByRun("r1")
	if err != nil || len(byRun) != 1 {
		t.Fatalf("find by run failed: %v %+v", err, byRun)
	}
	bySession, _ := st.Executions.FindBySession("s1")
	if len(bySession) != 1 {
		t.Fatalf("find by session failed: %+v", bySession)
	}
	byTool, _ := st.Executions.FindByTool("calculator")
	if len(byTool) != 1 {
		t.Fatalf("find by tool failed: %+v", byTool)
	}

	// Reopen the store and verify recovery plus code field.
	st2, err := file.New(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := st2.Executions.FindByCall("c1")
	if err != nil {
		t.Fatalf("find by call after recovery failed: %v", err)
	}
	if got.RecordID != "rec_1" || got.Code != "UNKNOWN_TOOL" {
		t.Fatalf("recovered record mismatch: %+v", got)
	}
}
