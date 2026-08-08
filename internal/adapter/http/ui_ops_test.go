package httpapi

import (
	"net/http"
	"testing"
)

func TestUIOpsOperatorOnly(t *testing.T) {
	ts, _ := newChatTestServer(t)
	resp, body := doUI(t, http.MethodGet, ts.URL+"/v1/ui/eval-reports", "tok-admin", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin reports %d %s", resp.StatusCode, body)
	}
	resp, body = doUI(t, http.MethodGet, ts.URL+"/v1/ui/eval-reports", "tok-alice", nil)
	if resp.StatusCode != http.StatusForbidden || !containsStr(string(body), "OPERATOR_REQUIRED") {
		t.Fatalf("alice reports %d %s", resp.StatusCode, body)
	}
	resp, body = doUI(t, http.MethodGet, ts.URL+"/v1/ui/governance", "tok-admin", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("governance %d %s", resp.StatusCode, body)
	}
	resp, body = doUI(t, http.MethodGet, ts.URL+"/v1/ui/tool-executions", "tok-admin", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("tool executions %d %s", resp.StatusCode, body)
	}
}

func containsStr(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
