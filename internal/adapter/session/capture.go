package session

import (
	"fmt"
	"time"

	corectx "numen/internal/core/context"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

// CaptureRun appends one assistant message and one tool message per tool call
// to the session history after a run finishes.
func CaptureRun(r run.Run, store corectx.SessionStore) error {
	if store == nil {
		return nil
	}
	if len(r.ToolCalls) == 0 {
		return nil
	}
	now := time.Now()
	toolCalls := make([]corectx.ToolCall, 0, len(r.ToolCalls))
	for _, c := range r.ToolCalls {
		toolCalls = append(toolCalls, corectx.ToolCall{
			ID:        toolCallID(c),
			Name:      c.ToolName,
			Arguments: c.Input,
		})
	}
	assistant := corectx.Message{
		ID:        fmt.Sprintf("assistant-%s", r.RunID),
		Role:      corectx.RoleAssistant,
		Content:   "Executed tools.",
		ToolCalls: toolCalls,
		CreatedAt: now,
	}
	if err := store.AppendMessage(string(r.SessionID), assistant); err != nil {
		return err
	}
	for _, c := range r.ToolCalls {
		content := c.Result.Content
		if content == "" {
			content = c.Result.Message
		}
		msg := corectx.Message{
			ID:         fmt.Sprintf("tool-%s-%s", r.RunID, c.CallID),
			Role:       corectx.RoleTool,
			ToolCallID: toolCallID(c),
			Content:    content,
			CreatedAt:  now,
		}
		if err := store.AppendMessage(string(r.SessionID), msg); err != nil {
			return err
		}
	}
	return nil
}

func toolCallID(c tool.Call) string {
	if c.ModelToolCallID != "" {
		return c.ModelToolCallID
	}
	return c.CallID
}
