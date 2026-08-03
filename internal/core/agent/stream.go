package agent

import "context"

// EventType is the stable SSE event taxonomy.
type EventType string

const (
	EventStart      EventType = "start"
	EventTextDelta  EventType = "text_delta"
	EventToolCall   EventType = "tool_call"
	EventToolResult EventType = "tool_result"
	EventTrace      EventType = "trace"
	EventDone       EventType = "done"
	EventError      EventType = "error"
)

// StreamEvent is one structured event emitted by the loop.
type StreamEvent struct {
	Type      EventType      `json:"type"`
	RunID     string         `json:"runId"`
	SessionID string         `json:"sessionId"`
	Payload   map[string]any `json:"payload,omitempty"`
}

// EventSink receives lifecycle events. Plain chat passes nil.
type EventSink interface {
	Emit(context.Context, StreamEvent) error
}
