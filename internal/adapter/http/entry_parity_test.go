package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"numen/internal/core/run"
)

func TestRESTChatUsesRestEntry(t *testing.T) {
	ts, st := newChatTestServer(t)
	body := `{"sessionId":"s1","userId":"u1","roleId":"default","content":"hello"}`
	resp, err := http.Post(ts.URL+"/v1/chat", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	traces, _ := st.Traces.ListAll()
	if !hasEntry(traces, "rest") {
		t.Fatal("rest entry missing from traces")
	}
}

func TestBrowserChatUsesBrowserEntry(t *testing.T) {
	ts, st := newChatTestServer(t)
	resp, _ := doUI(t, http.MethodPost, ts.URL+"/v1/ui/sessions", "tok-alice", map[string]any{
		"sessionId": "ui-entry",
		"roleId":    "default",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("session create failed")
	}
	httpResp, _ := doUI(t, http.MethodPost, ts.URL+"/v1/ui/chat/stream", "tok-alice", map[string]any{
		"sessionId": "ui-entry",
		"roleId":    "default",
		"content":   "hello",
	})
	if httpResp.StatusCode != http.StatusOK {
		t.Fatalf("browser chat failed %d", httpResp.StatusCode)
	}
	traces, _ := st.Traces.ListAll()
	if !hasEntry(traces, "browser") {
		t.Fatal("browser entry missing from traces")
	}
}

func hasEntry(traces []run.Trace, want string) bool {
	for _, tr := range traces {
		if string(tr.Entry) == want {
			return true
		}
	}
	return false
}
