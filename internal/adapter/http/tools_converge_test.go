package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"numen/internal/core/tool"
)

func TestToolExecutionFilterAppliedBeforePagination(t *testing.T) {
	ts, st := newChatTestServer(t)
	now := time.Now()
	for i, sid := range []string{"s1", "s2"} {
		if err := st.Executions.Record(tool.ToolExecutionRecord{
			RecordID:   "rec_" + string(rune('1'+i)),
			RunID:      "r1",
			SessionID:  sid,
			CallID:     "c" + string(rune('1'+i)),
			ToolName:   "calculator",
			Status:     tool.ResultSuccess,
			StartedAt:  now,
			FinishedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	resp, err := http.Get(ts.URL + "/v1/tool-executions?runId=r1&sessionId=s1&pageSize=1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	data := out["data"].(map[string]any)
	if data["total"] != float64(1) || len(data["records"].([]any)) != 1 {
		t.Fatalf("filter before pagination failed: %+v", data)
	}
}
