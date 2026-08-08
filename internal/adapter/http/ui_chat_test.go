package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func doUI(t *testing.T, method, url, token string, body any) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

func TestUISessionCreateAndChatStream(t *testing.T) {
	ts, _ := newChatTestServer(t)
	resp, body := doUI(t, http.MethodPost, ts.URL+"/v1/ui/sessions", "tok-alice", map[string]any{
		"sessionId": "ui-s1",
		"roleId":    "default",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create session %d %s", resp.StatusCode, body)
	}
	resp, body = doUI(t, http.MethodPost, ts.URL+"/v1/ui/chat/stream", "tok-alice", map[string]any{
		"sessionId": "ui-s1",
		"roleId":    "default",
		"content":   "hello",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chat stream %d %s", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("not an event stream: %s", ct)
	}
	if !strings.Contains(string(body), "event: done") {
		t.Fatalf("missing done event: status=%d len=%d body=%q", resp.StatusCode, len(body), body)
	}
	resp, body = doUI(t, http.MethodGet, ts.URL+"/v1/ui/sessions/ui-s1/traces", "tok-alice", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("session traces %d %s", resp.StatusCode, body)
	}
}

func TestUIRolesMemorySkills(t *testing.T) {
	ts, _ := newChatTestServer(t)
	resp, body := doUI(t, http.MethodGet, ts.URL+"/v1/ui/roles", "tok-admin", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("roles %d %s", resp.StatusCode, body)
	}
	resp, body = doUI(t, http.MethodGet, ts.URL+"/v1/ui/skills", "tok-admin", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("skills %d %s", resp.StatusCode, body)
	}
	resp, body = doUI(t, http.MethodGet, ts.URL+"/v1/ui/memories?sessionId=admin&roleId=default&query=hello", "tok-admin", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("memories %d %s", resp.StatusCode, body)
	}
}
