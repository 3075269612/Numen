package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestIMBindingAndSendFlow(t *testing.T) {
	ts, _ := newChatTestServer(t)
	resp, body := doIM(t, http.MethodGet, ts.URL+"/im/v1/bind/status?accountId=im-alice", nil)
	if resp.StatusCode != http.StatusOK || !containsStr(string(body), `"bound":false`) {
		t.Fatalf("unbound status %d %s", resp.StatusCode, body)
	}
	resp, body = doUI(t, http.MethodPost, ts.URL+"/im/v1/bind/start", "tok-alice", map[string]any{
		"accountId": "im-alice",
		"userId":    "alice",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bind start %d %s", resp.StatusCode, body)
	}
	var start map[string]any
	_ = json.Unmarshal(body, &start)
	code := start["data"].(map[string]any)["code"].(string)
	resp, body = doIM(t, http.MethodPost, ts.URL+"/im/v1/bind/confirm", map[string]any{
		"accountId": "im-alice",
		"code":      code,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bind confirm %d %s", resp.StatusCode, body)
	}
	resp, body = doIM(t, http.MethodGet, ts.URL+"/im/v1/bind/status?accountId=im-alice", nil)
	if resp.StatusCode != http.StatusOK || !containsStr(string(body), `"bound":true`) {
		t.Fatalf("bound status %d %s", resp.StatusCode, body)
	}
	resp, body = doIM(t, http.MethodPost, ts.URL+"/im/v1/send", map[string]any{
		"accountId": "im-alice",
		"content":   "hello",
	})
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("im send %d %s", resp.StatusCode, body)
	}
	resp, body = doIM(t, http.MethodGet, ts.URL+"/im/v1/messages?accountId=im-alice", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("im messages %d %s", resp.StatusCode, body)
	}
}

func TestIMUnboundRejected(t *testing.T) {
	ts, _ := newChatTestServer(t)
	resp, body := doIM(t, http.MethodPost, ts.URL+"/im/v1/send", map[string]any{
		"accountId": "nobody",
		"content":   "hi",
	})
	if resp.StatusCode != http.StatusForbidden || !containsStr(string(body), "IM_NOT_BOUND") {
		t.Fatalf("unbound send %d %s", resp.StatusCode, body)
	}
}

func TestIMBindStartRequiresToken(t *testing.T) {
	ts, _ := newChatTestServer(t)
	resp, body := doIM(t, http.MethodPost, ts.URL+"/im/v1/bind/start", map[string]any{
		"accountId": "im-unauth",
		"userId":    "alice",
	})
	if resp.StatusCode != http.StatusUnauthorized || !containsStr(string(body), "TOKEN_REQUIRED") {
		t.Fatalf("unauthenticated bind start %d %s", resp.StatusCode, body)
	}
}

func TestIMCommandSwitch(t *testing.T) {
	ts, _ := newChatTestServer(t)
	resp, body := doUI(t, http.MethodPost, ts.URL+"/im/v1/bind/start", "tok-admin", map[string]any{
		"accountId": "im-admin",
		"userId":    "admin",
	})
	var start map[string]any
	_ = json.Unmarshal(body, &start)
	code := start["data"].(map[string]any)["code"].(string)
	_, _ = doIM(t, http.MethodPost, ts.URL+"/im/v1/bind/confirm", map[string]any{"accountId": "im-admin", "code": code})
	resp, body = doIM(t, http.MethodPost, ts.URL+"/im/v1/send", map[string]any{
		"accountId": "im-admin",
		"content":   "/session admin",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("command switch %d %s", resp.StatusCode, body)
	}
}

func doIM(t *testing.T, method, url string, body any) (*http.Response, []byte) {
	t.Helper()
	return doUI(t, method, url, "", body)
}
