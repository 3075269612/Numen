package fake

import (
	"context"
	"encoding/json"
	"fmt"

	corectx "numen/internal/core/context"
)

// Client is a programmable model client for deterministic tests.
type Client struct {
	ResponseFunc func(corectx.ChatRequest) (corectx.ChatResponse, error)
}

// New returns a client that emits a JSON summary by default.
func New() *Client {
	return &Client{ResponseFunc: func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		b, _ := json.Marshal(map[string]any{
			"summary": "summarized",
			"memory_writes": []map[string]string{
				{"category": "EVENT", "content": "fact"},
			},
		})
		return corectx.ChatResponse{Content: string(b), Usage: corectx.UsageInfo{InputTokens: 100000, OutputTokens: 100}}, nil
	}}
}

// Chat invokes the programmable response function.
func (c *Client) Chat(ctx context.Context, req corectx.ChatRequest) (corectx.ChatResponse, error) {
	if ctx == nil {
		return corectx.ChatResponse{}, fmt.Errorf("nil context")
	}
	if c.ResponseFunc == nil {
		return corectx.ChatResponse{}, fmt.Errorf("fake response not configured")
	}
	return c.ResponseFunc(req)
}
