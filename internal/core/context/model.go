package context

import (
	"context"
	"encoding/json"
	"time"
)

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

// ReliabilitySignals summarizes run-level health signals.
type ReliabilitySignals struct {
	ModelCallCount   int      `json:"modelCallCount"`
	ToolSuccessCount int      `json:"toolSuccessCount"`
	ToolFailureCount int      `json:"toolFailureCount"`
	ToolDeniedCount  int      `json:"toolDeniedCount"`
	RunDuration      Duration `json:"runDuration"`
}

// Duration marshals as a Go duration string in JSON contracts.
type Duration time.Duration

func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(d).String())
}

// ChatRequest is the model-boundary request envelope.
type ChatRequest struct {
	Messages    []Message
	Tools       []ToolSpec
	MaxTokens   int
	Temperature float64
	Stream      bool
}

// AttachmentInput is the transient current-round attachment body.
type AttachmentInput struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Ref       string `json:"ref,omitempty"`
	MimeType  string `json:"mimeType"`
	SizeBytes int64  `json:"sizeBytes"`
	Data      []byte `json:"-"`
}

// ChatResponse is the model-boundary response envelope.
type ChatResponse struct {
	Content      string
	ToolCalls    []ToolCall `json:"toolCalls,omitempty"`
	FinishReason string     `json:"finishReason,omitempty"`
	Usage        UsageInfo
}

// ToolSpec is the provider-neutral tool definition sent to a model.
type ToolSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// ModelClient is the replaceable boundary to any model provider.
type ModelClient interface {
	Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)
	Stream(ctx context.Context, req ChatRequest, onDelta StreamCallback) (ChatResponse, error)
}
