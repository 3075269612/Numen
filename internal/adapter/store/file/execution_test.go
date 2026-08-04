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

func TestFileExecutionStoreEnrichedAndPaged(t *testing.T) {
	root := t.TempDir()
	st, err := file.New(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i := 1; i <= 3; i++ {
		if err := st.Executions.Record(tool.ToolExecutionRecord{
			RecordID:            "rec_" + string(rune('0'+i)),
			RunID:               "r1",
			SessionID:           "s1",
			CallID:              "c" + string(rune('0'+i)),
			ToolName:            "calculator",
			Status:              tool.ResultSuccess,
			Arguments:           map[string]any{"expression": i},
			ModelVisibleContent: "3",
			StartedAt:           now,
			FinishedAt:          now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	page, err := st.Executions.FindByRun("r1", tool.ToolQuery{Page: 1, PageSize: 2})
	if err != nil || len(page) != 2 {
		t.Fatalf("paged query failed: %v %+v", err, page)
	}
	rec, err := st.Executions.FindByCall("c2")
	if err != nil || rec.Arguments["expression"] != float64(2) || rec.ModelVisibleContent != "3" {
		t.Fatalf("enriched record mismatch: %v %+v", err, rec)
	}
}
