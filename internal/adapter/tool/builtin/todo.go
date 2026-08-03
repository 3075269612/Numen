package builtin

import (
	"context"

	"numen/internal/core/run"
	"numen/internal/core/tool"
)

// TodoStore persists session-scoped todo items.
type TodoStore interface {
	WriteTodo(userID, sessionID, task string) error
}

// TodoToolHandler creates a todo item.
type TodoToolHandler struct {
	Store TodoStore
}

func (h *TodoToolHandler) Name() string { return "todo" }

func (h *TodoToolHandler) Risk() tool.RiskLevel { return tool.RiskLow }

func (h *TodoToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "todo",
		Description: "Create a todo item in the current session.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"task": map[string]any{"type": "string", "description": "Task description"},
			},
			"required": []any{"task"},
		},
		RiskLevel:        tool.RiskLow,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *TodoToolHandler) Run(ctx context.Context, input map[string]any) tool.Result {
	task, _ := input["task"].(string)
	rc, _ := run.RunContextFrom(ctx)
	if h.Store == nil {
		return tool.Error(tool.KindToolError, "MEMORY_UNAVAILABLE", "todo store not configured")
	}
	if err := h.Store.WriteTodo(rc.UserID, rc.SessionID, task); err != nil {
		return tool.Error(tool.KindToolError, "TODO_SAVE_FAILED", err.Error())
	}
	return tool.Success(map[string]any{"created": true, "task": task})
}
