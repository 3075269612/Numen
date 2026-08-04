package evalhttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"numen/internal/core/eval"
)

func TestDriverRunsGoldenCase(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/chat/stream":
			w.Header().Set("Content-Type", "text/event-stream")
			body := `event: text_delta
data: {"text":"42"}

event: tool_call
data: {"id":"c1","name":"calculator","arguments":{"expression":"1+2"}}

event: tool_result
data: {"callId":"c1","toolName":"calculator","status":"SUCCESS"}

event: done
data: {"runId":"run1","sessionId":"eval-c1-main","status":"succeeded","usage":{"inputTokens":10,"outputTokens":5}}

`
			_, _ = w.Write([]byte(body))
		case r.URL.Path == "/v1/runs/run1/traces":
			writeEnvelope(w, map[string]any{
				"runId": "run1",
				"traces": map[string]any{
					"items": []map[string]any{{
						"traceId": "t1", "runId": "run1", "sessionId": "eval-c1-main",
						"eventType": "BACKGROUND_REVIEW_STARTED", "payload": map[string]any{"reviewId": "r1"},
						"timestamp": time.Now().Format(time.RFC3339),
					}},
				},
			})
		case r.URL.Path == "/v1/reviews":
			writeEnvelope(w, map[string]any{
				"reviews": []map[string]any{{
					"reviewId": "r1", "status": "succeeded",
					"memoryWrites": []string{"m1"}, "skillWrites": []string{},
				}},
			})
		case r.URL.Path == "/v1/version":
			writeEnvelope(w, map[string]any{"version": "test", "model": "fake-model", "storeMode": "memory", "toolCount": 2})
		case r.URL.Path == "/v1/tools":
			writeEnvelope(w, map[string]any{"tools": []map[string]any{{"name": "calculator"}}})
		default:
			writeEnvelope(w, map[string]any{})
		}
	}))
	defer server.Close()

	expectReview := true
	c := eval.GoldenCase{
		ID: "c1", Category: "tool_call", UserMessage: "calc 1+2",
		EnabledTools: []string{"calculator"}, ExpectedTool: "calculator",
		ExpectedParams: map[string]any{"expression": "1+2"}, ExpectReview: &expectReview,
	}
	cfg := eval.RunConfig{BaseURL: server.URL, UserID: "u", SessionPrefix: "eval-", ReviewWait: 200 * time.Millisecond}
	driver := &Driver{}
	out, err := driver.Run(context.Background(), c, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != "succeeded" || out.FinalContent != "42" {
		t.Fatalf("unexpected outcome %+v", out)
	}
	if !out.CalledTool("calculator") {
		t.Fatalf("expected calculator call, got %+v", out.ToolCalls)
	}
	if out.Review == nil || !out.Review.Triggered || out.Review.MemoryWrites != 1 {
		t.Fatalf("expected triggered review, got %+v", out.Review)
	}
	snap := driver.Snapshot(context.Background(), server.URL)
	if !snap.Recorded || snap.AgentVersion != "test" || snap.Model != "fake-model" || len(snap.Tools) != 1 {
		t.Fatalf("unexpected snapshot %+v", snap)
	}
}

func writeEnvelope(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "data": data})
}

func TestJoinURL(t *testing.T) {
	if got := joinURL("http://x/", "/v1/chat"); got != "http://x/v1/chat" {
		t.Fatalf("unexpected join %q", got)
	}
}

func TestNormalizeStatus(t *testing.T) {
	if got := normalizeStatus("DENIED"); got != "denied" {
		t.Fatalf("unexpected status %q", got)
	}
	if got := normalizeStatus(""); got != "error" {
		t.Fatalf("expected error for empty, got %q", got)
	}
}

func TestParseSSEIntegration(t *testing.T) {
	raw := "event: start\ndata: {}\n\nevent: done\ndata: {\"runId\":\"r\"}\n\n"
	var types []string
	if err := ParseSSE(strings.NewReader(raw), func(ev SSEEvent) error {
		types = append(types, ev.Event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(types, ",") != "start,done" {
		t.Fatalf("unexpected %v", types)
	}
}

var _ = fmt.Sprintf
