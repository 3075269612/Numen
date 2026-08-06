package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"numen/internal/core/run"
	"numen/internal/core/tool"
)

func TestToolExecutionFilterAppliedBeforePagination(t *testing.T) {
	ts, st := newChatTestServer(t)
	now := time.Now()
	if err := st.Runs.Create(run.Run{
		RunID: "r1", SessionID: "s1", UserID: "u1", RoleID: "assistant",
		Status: run.StatusSucceeded, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	for i, sid := range []string{"s1", "s2"} {
		if err := st.Executions.Record(tool.ToolExecutionRecord{
			RecordID:   "rec_" + string(rune('1'+i)),
			RunID:      "r1",
			SessionID:  sid,
			UserID:     "u1",
			RoleID:     "assistant",
			CallID:     "c" + string(rune('1'+i)),
			ToolName:   "calculator",
			Status:     tool.ResultSuccess,
			StartedAt:  now,
			FinishedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	resp, err := http.Get(ts.URL + "/v1/tool-executions?runId=r1&sessionId=s1&userId=u1&roleId=assistant&pageSize=1")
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
