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

// ModelCallMetric captures one model call's usage and latency.
type ModelCallMetric struct {
	InputTokens       int           `json:"inputTokens"`
	OutputTokens      int           `json:"outputTokens"`
	FirstTokenLatency time.Duration `json:"firstTokenLatency"`
	TotalLatency      time.Duration `json:"totalLatency"`
	FinishReason      string        `json:"finishReason,omitempty"`
	Error             string        `json:"error,omitempty"`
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
