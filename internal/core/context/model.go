package context

import "context"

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
	Content string
	Usage   UsageInfo
}

// ModelClient is the replaceable boundary to any model provider.
type ModelClient interface {
	Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)
}
