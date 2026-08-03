package sse

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"numen/internal/core/agent"
)

func TestEmitterWritesEventOrder(t *testing.T) {
	var buf bytes.Buffer
	e := New(&buf)
	events := []agent.StreamEvent{
		{Type: agent.EventStart, Payload: map[string]any{"runId": "r1"}},
		{Type: agent.EventTextDelta, Payload: map[string]any{"text": "hi"}},
		{Type: agent.EventToolCall, Payload: map[string]any{"id": "c1"}},
		{Type: agent.EventToolResult, Payload: map[string]any{"callId": "c1"}},
		{Type: agent.EventTrace, Payload: map[string]any{"action": "model_responded"}},
		{Type: agent.EventDone, Payload: map[string]any{"status": "succeeded"}},
	}
	for _, ev := range events {
		if err := e.Emit(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
	}
	out := buf.String()
	order := []string{"event: start", "event: text_delta", "event: tool_call", "event: tool_result", "event: trace", "event: done"}
	last := -1
	for _, want := range order {
		idx := strings.Index(out[last+1:], want)
		if idx < 0 {
			t.Fatalf("missing %q in output:\n%s", want, out)
		}
		last += idx + len(want) - 1
	}
}

func TestEmitterWritesCanceledError(t *testing.T) {
	var buf bytes.Buffer
	e := New(&buf)
	if err := e.Emit(context.Background(), agent.StreamEvent{
		Type:    agent.EventError,
		Payload: map[string]any{"code": agent.CodeInterrupted, "reason": "canceled"},
	}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "event: error") || !strings.Contains(out, `"reason":"canceled"`) {
		t.Fatalf("canceled error event missing:\n%s", out)
	}
}
