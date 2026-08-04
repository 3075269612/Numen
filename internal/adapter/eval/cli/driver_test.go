package evalcli

import (
	"encoding/json"
	"reflect"
	"testing"

	"numen/internal/core/eval"
)

func TestStoreArgs(t *testing.T) {
	got := storeArgs(eval.RunConfig{StoreMode: "memory"})
	if !reflect.DeepEqual(got, []string{"--store", "memory"}) {
		t.Fatalf("unexpected args %v", got)
	}
	got = storeArgs(eval.RunConfig{StoreMode: "file", DataDir: "data"})
	if !reflect.DeepEqual(got, []string{"--store", "file", "--data-dir", "data"}) {
		t.Fatalf("unexpected args %v", got)
	}
}

func TestNormalizeStatus(t *testing.T) {
	cases := map[string]string{
		"SUCCESS":    "success",
		"succeeded":  "success",
		"DENIED":     "denied",
		"TIMED_OUT":  "timeout",
		"CANCELLED":  "cancelled",
		"UNFINISHED": "unfinished",
		"":           "error",
	}
	for in, want := range cases {
		if got := normalizeStatus(in); got != want {
			t.Fatalf("normalizeStatus(%q)=%q want %q", in, got, want)
		}
	}
}

func TestChatDataParsing(t *testing.T) {
	raw := `{
		"runId":"r1",
		"sessionId":"s1",
		"status":"succeeded",
		"finalMessage":{"content":"hello"},
		"usage":{"inputTokens":10,"outputTokens":5},
		"toolCalls":[{"callId":"c1","name":"calculator","status":"succeeded","input":{"expression":"1+2"},"result":{"status":"SUCCESS"}}]
	}`
	var data chatData
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatal(err)
	}
	if data.RunID != "r1" || data.FinalMessage.Content != "hello" || data.Usage.InputTokens != 10 {
		t.Fatalf("unexpected data %+v", data)
	}
	if len(data.ToolCalls) != 1 || data.ToolCalls[0].Name != "calculator" {
		t.Fatalf("unexpected tool calls %+v", data.ToolCalls)
	}
}
