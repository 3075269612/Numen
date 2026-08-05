package deterministic

import (
	"context"
	"strings"
	"testing"

	corectx "numen/internal/core/context"
)

func TestDeterministicCalculatorLoop(t *testing.T) {
	c := New()
	first, err := c.Chat(context.Background(), corectx.ChatRequest{
		Messages: []corectx.Message{{ID: "u1", Role: corectx.RoleUser, Content: "请计算 1+2"}},
		Tools:    []corectx.ToolSpec{{Name: "calculator"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.ToolCalls) != 1 || first.ToolCalls[0].Name != "calculator" {
		t.Fatalf("expected calculator tool call, got %+v", first.ToolCalls)
	}
	if first.FinishReason != "tool_calls" {
		t.Fatalf("finish reason=%q", first.FinishReason)
	}

	second, err := c.Chat(context.Background(), corectx.ChatRequest{
		Messages: []corectx.Message{
			{ID: "u1", Role: corectx.RoleUser, Content: "请计算 1+2"},
			{ID: "a1", Role: corectx.RoleAssistant, ToolCalls: first.ToolCalls},
			{ID: "t1", Role: corectx.RoleTool, ToolCallID: "call_deterministic_calc", Content: "3"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(second.Content, "计算完成") || second.FinishReason != "stop" {
		t.Fatalf("unexpected second response: %+v", second)
	}
}

func TestDeterministicEchoWithoutTools(t *testing.T) {
	c := New()
	resp, err := c.Chat(context.Background(), corectx.ChatRequest{
		Messages: []corectx.Message{{ID: "u1", Role: corectx.RoleUser, Content: "hello"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.ToolCalls) != 0 || !strings.Contains(resp.Content, "hello") {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestDeterministicStreamEmitsDeltas(t *testing.T) {
	c := New()
	var got string
	resp, err := c.Stream(context.Background(), corectx.ChatRequest{
		Messages: []corectx.Message{{ID: "u1", Role: corectx.RoleUser, Content: "hello"}},
	}, func(d corectx.StreamDelta) error {
		got += d.Text
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != resp.Content || !strings.Contains(got, "hello") {
		t.Fatalf("stream mismatch: got=%q resp=%q", got, resp.Content)
	}
}
