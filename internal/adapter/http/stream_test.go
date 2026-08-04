package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestChatStreamEmitsStartAndDone(t *testing.T) {
	ts, _ := newChatTestServer(t)
	body, _ := json.Marshal(map[string]any{"sessionId": "s1", "userId": "u1", "roleId": "default", "content": "hello"})
	resp, err := http.Post(ts.URL+"/v1/chat/stream", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content type=%q", ct)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)
	if !strings.Contains(out, "event: start") {
		t.Fatalf("missing start event:\n%s", out)
	}
	if !strings.Contains(out, "event: done") {
		t.Fatalf("missing done event:\n%s", out)
	}
	if strings.Contains(out, "event: error") {
		t.Fatalf("unexpected error event:\n%s", out)
	}
}

func TestChatStreamEmitsTraceAndDoneUsage(t *testing.T) {
	ts, _ := newChatTestServer(t)
	body, _ := json.Marshal(map[string]any{"sessionId": "s1", "userId": "u1", "roleId": "default", "content": "hello"})
	resp, err := http.Post(ts.URL+"/v1/chat/stream", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)
	if strings.Count(out, "event: trace") == 0 {
		t.Fatalf("missing trace events:\n%s", out)
	}
	doneIdx := strings.Index(out, "event: done")
	if doneIdx < 0 || !strings.Contains(out[doneIdx:], `"usage"`) || !strings.Contains(out[doneIdx:], `"reliability"`) {
		t.Fatalf("done event missing usage/reliability:\n%s", out)
	}
}
