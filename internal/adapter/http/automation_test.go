package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"numen/internal/core/run"
)

func TestAutomationWriteRequiresValidSourceTrace(t *testing.T) {
	ts, st := newChatTestServer(t)
	_ = st.Traces.Append(run.Trace{
		TraceID: "trace-1", RunID: "r1", SessionID: "s1", UserID: "u1",
		RoleID: "assistant", Kind: "test", Timestamp: time.Now(),
	})
	body, _ := json.Marshal(map[string]any{
		"sourceTraceId": "trace-1",
		"userId":        "u1",
		"sessionId":     "s1",
		"roleId":        "assistant",
		"memoryWrites":  []map[string]any{{"category": "EVENT", "content": "ok"}},
		"skillWrites":   []map[string]any{},
	})
	resp, err := http.Post(ts.URL+"/v1/automation/writes", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid automation write returned %d", resp.StatusCode)
	}
	body, _ = json.Marshal(map[string]any{
		"sourceTraceId": "missing",
		"userId":        "u1",
		"sessionId":     "s1",
		"roleId":        "assistant",
		"memoryWrites":  []map[string]any{},
		"skillWrites":   []map[string]any{},
	})
	resp, err = http.Post(ts.URL+"/v1/automation/writes", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("invalid source trace returned %d", resp.StatusCode)
	}
}

func TestAutomationWriteRejectsMissingRoleID(t *testing.T) {
	ts, st := newChatTestServer(t)
	_ = st.Traces.Append(run.Trace{
		TraceID: "trace-role", RunID: "r1", SessionID: "s1", UserID: "u1",
		RoleID: "assistant", Kind: "test", Timestamp: time.Now(),
	})
	body, _ := json.Marshal(map[string]any{
		"sourceTraceId": "trace-role",
		"userId":        "u1",
		"sessionId":     "s1",
		"memoryWrites":  []map[string]any{},
		"skillWrites":   []map[string]any{},
	})
	resp, err := http.Post(ts.URL+"/v1/automation/writes", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing roleId returned %d", resp.StatusCode)
	}
}
