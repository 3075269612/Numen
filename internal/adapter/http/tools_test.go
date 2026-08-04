package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"numen/internal/core/artifact"
)

func TestToolsEndpointListsUnifiedDefinitions(t *testing.T) {
	ts := newTestServer(t)
	resp, err := http.Get(ts.URL + "/v1/tools")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	tools := out["data"].(map[string]any)["tools"].([]any)
	if len(tools) != 2 {
		t.Fatalf("expected 2 model-visible tools (no alias), got %d", len(tools))
	}
}

func TestToolExecutionsEndpointAfterRun(t *testing.T) {
	ts := newTestServer(t)
	resp, out := postJSON(t, ts.URL+"/v1/runs", map[string]any{
		"sessionId": "s1",
		"userId":    "u1",
		"roleId":    "default",
		"tools":     []map[string]any{{"name": "echo", "input": map[string]any{}}},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("unexpected status: %d", resp.StatusCode)
	}
	runID := out["data"].(map[string]any)["runId"].(string)
	waitForRun(t, ts, runID)
	execResp, err := http.Get(ts.URL + "/v1/tool-executions?runId=" + runID + "&userId=u1&sessionId=s1&roleId=default")
	if err != nil {
		t.Fatal(err)
	}
	defer execResp.Body.Close()
	var execOut map[string]any
	if err := json.NewDecoder(execResp.Body).Decode(&execOut); err != nil {
		t.Fatal(err)
	}
	records := execOut["data"].(map[string]any)["records"].([]any)
	if len(records) != 1 {
		t.Fatalf("expected 1 execution record, got %d", len(records))
	}
}

func TestArtifactEndpoint(t *testing.T) {
	ts, arts := newTestServerWithStore(t)
	// Store an artifact directly through the app's store.
	if err := arts.Create(artifact.ToolArtifact{
		ArtifactID:  "art_http_1",
		CallID:      "c1",
		ToolName:    "file_read",
		UserID:      "u1",
		SessionID:   "s1",
		RoleID:      "assistant",
		ContentType: "text/plain",
		SizeBytes:   5,
		Content:     "hello",
		CreatedAt:   time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(ts.URL + "/v1/artifacts/art_http_1?userId=u1&sessionId=s1&roleId=assistant")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true || out["data"].(map[string]any)["content"] != "hello" {
		t.Fatalf("artifact endpoint failed: %+v", out)
	}
}

func waitForRun(t *testing.T, ts *httptest.Server, runID string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(ts.URL + "/v1/runs/" + runID + "?userId=u1&sessionId=s1&roleId=default")
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		status := out["data"].(map[string]any)["status"].(string)
		if status == "succeeded" || status == "failed" || status == "cancelled" || status == "timed_out" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("run %s never reached terminal state", runID)
}
