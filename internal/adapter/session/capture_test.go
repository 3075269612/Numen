package session

import (
	"testing"

	sessionmemory "numen/internal/adapter/session/memory"
	corectx "numen/internal/core/context"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

func TestCaptureRunWritesAssistantAndToolMessages(t *testing.T) {
	store := sessionmemory.New()
	if err := store.Create(corectx.Session{SessionID: "s1", UserID: "u1"}); err != nil {
		t.Fatal(err)
	}
	r := run.Run{
		RunID: "r1", SessionID: "s1", UserID: "u1",
		ToolCalls: []tool.Call{{
			CallID: "call_1", ToolName: "calculator",
			Input:  map[string]any{"expression": "1+2"},
			Result: tool.Result{Status: tool.ResultSuccess, Content: "3"},
		}},
	}
	if err := CaptureRun(r, store); err != nil {
		t.Fatal(err)
	}
	messages, err := store.LoadMessages("s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || messages[0].Role != corectx.RoleAssistant || messages[1].ToolCallID != "call_1" {
		t.Fatalf("capture mismatch: %+v", messages)
	}
}
