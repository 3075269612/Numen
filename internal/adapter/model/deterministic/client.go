package deterministic

import (
	"context"
	"fmt"
	"strings"

	corectx "numen/internal/core/context"
)

// Client is a scripted local model used when no external service is configured.
// It completes one calculator tool-call round so the harness loop can be
// validated offline without network access.
type Client struct{}

// New returns a deterministic model client.
func New() *Client {
	return &Client{}
}

// Chat returns a deterministic response without network access.
func (c *Client) Chat(ctx context.Context, req corectx.ChatRequest) (corectx.ChatResponse, error) {
	if ctx == nil {
		return corectx.ChatResponse{}, fmt.Errorf("nil context")
	}
	return c.respond(req), nil
}

// Stream emits the deterministic response as text deltas.
func (c *Client) Stream(ctx context.Context, req corectx.ChatRequest, onDelta corectx.StreamCallback) (corectx.ChatResponse, error) {
	if ctx == nil {
		return corectx.ChatResponse{}, fmt.Errorf("nil context")
	}
	resp := c.respond(req)
	if onDelta != nil {
		for _, r := range resp.Content {
			if err := onDelta(corectx.StreamDelta{Text: string(r)}); err != nil {
				return corectx.ChatResponse{}, err
			}
		}
	}
	return resp, nil
}

func (c *Client) respond(req corectx.ChatRequest) corectx.ChatResponse {
	last := lastMessage(req.Messages)
	if last != nil && last.Role == corectx.RoleTool {
		return corectx.ChatResponse{
			Content:      "计算完成：" + last.Content,
			FinishReason: "stop",
			Usage:        corectx.UsageInfo{InputTokens: 20, OutputTokens: 8},
		}
	}
	if hasCalculatorTool(req.Tools) && containsCalcPrompt(req.Messages) {
		return corectx.ChatResponse{
			ToolCalls: []corectx.ToolCall{{
				ID:        "call_deterministic_calc",
				Name:      "calculator",
				Arguments: map[string]any{"expression": "1+2"},
			}},
			FinishReason: "tool_calls",
			Usage:        corectx.UsageInfo{InputTokens: 10, OutputTokens: 5},
		}
	}
	content := "确定性回复："
	if last != nil && last.Content != "" {
		content += strings.TrimSpace(last.Content)
	}
	return corectx.ChatResponse{
		Content:      content,
		FinishReason: "stop",
		Usage:        corectx.UsageInfo{InputTokens: 10, OutputTokens: 5},
	}
}

func lastMessage(messages []corectx.Message) *corectx.Message {
	if len(messages) == 0 {
		return nil
	}
	return &messages[len(messages)-1]
}

func hasCalculatorTool(tools []corectx.ToolSpec) bool {
	for _, t := range tools {
		if t.Name == "calculator" {
			return true
		}
	}
	return false
}

func containsCalcPrompt(messages []corectx.Message) bool {
	for _, m := range messages {
		if m.Role == corectx.RoleUser && (strings.Contains(m.Content, "计算") || strings.Contains(strings.ToLower(m.Content), "calc")) {
			return true
		}
	}
	return false
}
