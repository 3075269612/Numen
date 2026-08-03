package context

import "context"

// StreamDelta is one model text delta emitted during a streaming response.
type StreamDelta struct {
	Text string
}

// StreamCallback receives model deltas and can abort the stream with an error.
type StreamCallback func(StreamDelta) error

// UsageInfo carries real model token usage returned by a provider.
type UsageInfo struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens"`
}

// ChatRequest is the model-boundary request envelope.
type ChatRequest struct {
	Messages    []Message
	MaxTokens   int
	Temperature float64
	Stream      bool
}

// ChatResponse is the model-boundary response envelope.
type ChatResponse struct {
	Content      string
	ToolCalls    []ToolCall `json:"toolCalls,omitempty"`
	FinishReason string     `json:"finishReason,omitempty"`
	Usage        UsageInfo
}

// ModelClient is the replaceable boundary to any model provider.
type ModelClient interface {
	Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)
	Stream(ctx context.Context, req ChatRequest, onDelta StreamCallback) (ChatResponse, error)
}
