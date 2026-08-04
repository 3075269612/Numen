package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"numen/internal/core/run"
)

func TestRunOwnershipBoundary(t *testing.T) {
	ts, st := newChatTestServer(t)
	r := run.Run{
		RunID: "run-owner", SessionID: "s1", UserID: "u1", RoleID: "assistant",
		Status: run.StatusSucceeded, CreatedAt: time.Now(),
	}
	if err := st.Runs.Create(r); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(ts.URL + "/v1/runs/run-owner?userId=bob&sessionId=s1&roleId=assistant")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-user read returned %d", resp.StatusCode)
	}
	resp, err = http.Get(ts.URL + "/v1/runs/run-owner?userId=u1&sessionId=s1&roleId=assistant")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("owner read returned %d", resp.StatusCode)
	}
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out["ok"] != true {
		t.Fatalf("owner read failed: %+v", out)
	}
}

func TestChatRejectsSessionOwnedByAnotherUser(t *testing.T) {
	ts, _ := newChatTestServer(t)
	body, _ := json.Marshal(map[string]any{
		"sessionId": "s1", "userId": "u2", "roleId": "default", "content": "hello",
	})
	resp, err := http.Post(ts.URL+"/v1/chat", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-user session chat returned %d", resp.StatusCode)
	}
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out["error"].(map[string]any)["code"] != "IDENTITY_BOUNDARY" {
		t.Fatalf("unexpected error: %+v", out)
	}
}

func TestResumePreservesRoleID(t *testing.T) {
	ts, st := newChatTestServer(t)
	original := run.Run{
		RunID: "run-resume-role", SessionID: "s1", UserID: "u1", RoleID: "assistant",
		Status: run.StatusInterrupted, Stage: run.StageInterrupted,
		CreatedAt: time.Now(), StartedAt: time.Now(), TraceID: run.NewTraceID(),
		MaxModelCalls: 10, MaxToolCalls: 20,
	}
	if err := st.Runs.Create(original); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(ts.URL+"/v1/runs/run-resume-role/resume?userId=u1&sessionId=s1&roleId=assistant", "application/json", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("resume returned %d: %+v", resp.StatusCode, out)
	}
	if out["data"].(map[string]any)["roleId"] != "assistant" {
		t.Fatalf("resumed run lost roleId: %+v", out["data"])
	}
}
