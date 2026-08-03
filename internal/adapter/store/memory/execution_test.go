package memory_test

import (
	"testing"
	"time"

	"numen/internal/adapter/store/memory"
	"numen/internal/core/tool"
)

func TestMemoryExecutionStoreQueries(t *testing.T) {
	s := memory.NewExecutionStore()
	now := time.Now()
	for i := 1; i <= 2; i++ {
		rec := tool.ToolExecutionRecord{
			RecordID:   "rec_" + string(rune('0'+i)),
			RunID:      "r1",
			SessionID:  "s1",
			UserID:     "u1",
			CallID:     "c" + string(rune('0'+i)),
			ToolName:   "calculator",
			Status:     tool.ResultSuccess,
			TraceID:    "trace_" + string(rune('0'+i)),
			StartedAt:  now,
			FinishedAt: now,
		}
		if err := s.Record(rec); err != nil {
			t.Fatal(err)
		}
	}
	byRun, err := s.FindByRun("r1")
	if err != nil || len(byRun) != 2 {
		t.Fatalf("find by run failed: %v %+v", err, byRun)
	}
	byCall, err := s.FindByCall("c2")
	if err != nil || byCall.RecordID != "rec_2" {
		t.Fatalf("find by call failed: %v %+v", err, byCall)
	}
}
