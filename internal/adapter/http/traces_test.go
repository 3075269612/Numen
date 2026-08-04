package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

func TestRunAndSessionTraceEndpoints(t *testing.T) {
	ts, _ := newChatTestServer(t)
	body, _ := json.Marshal(map[string]any{"sessionId": "s1", "userId": "u1", "roleId": "default", "content": "hello"})
	resp, err := http.Post(ts.URL+"/v1/chat", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var chatOut map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&chatOut); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	runID := chatOut["data"].(map[string]any)["runId"].(string)

	runResp, err := http.Get(ts.URL + "/v1/runs/" + runID + "/traces?page=1&pageSize=10&userId=u1&sessionId=s1&roleId=default")
	if err != nil {
		t.Fatal(err)
	}
	defer runResp.Body.Close()
	var runOut map[string]any
	if err := json.NewDecoder(runResp.Body).Decode(&runOut); err != nil {
		t.Fatal(err)
	}
	runPage := runOut["data"].(map[string]any)["traces"].(map[string]any)
	if runPage["total"] == nil || len(runPage["items"].([]any)) == 0 {
		t.Fatalf("run trace page invalid: %+v", runPage)
	}

	sessResp, err := http.Get(ts.URL + "/v1/sessions/s1/traces?page=1&pageSize=10&userId=u1&sessionId=s1&roleId=default")
	if err != nil {
		t.Fatal(err)
	}
	defer sessResp.Body.Close()
	var sessOut map[string]any
	if err := json.NewDecoder(sessResp.Body).Decode(&sessOut); err != nil {
		t.Fatal(err)
	}
	sessPage := sessOut["data"].(map[string]any)["traces"].(map[string]any)
	if sessPage["total"] == nil || len(sessPage["items"].([]any)) == 0 {
		t.Fatalf("session trace page invalid: %+v", sessPage)
	}
}

func TestRunErrorIncludesSessionID(t *testing.T) {
	ts, _ := newChatTestServer(t)
	body, _ := json.Marshal(map[string]any{"sessionId": "s1", "userId": "", "roleId": "default", "content": "hello"})
	resp, err := http.Post(ts.URL+"/v1/chat", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	errBody := out["error"].(map[string]any)
	if errBody["sessionId"] != "s1" {
		t.Fatalf("error missing sessionId: %+v", errBody)
	}
}

func TestRunNotFoundErrorIncludesRunID(t *testing.T) {
	ts, _ := newChatTestServer(t)
	resp, err := http.Get(ts.URL + "/v1/runs/missing-run?userId=u1&sessionId=s1&roleId=default")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	errBody := out["error"].(map[string]any)
	if errBody["runId"] != "missing-run" {
		t.Fatalf("error missing runId: %+v", errBody)
	}
}
