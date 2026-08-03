package memory

import (
	"context"

	"numen/internal/core/run"
	"numen/internal/core/tool"
)

// MemoryWriteToolHandler writes user-level persistent memory.
type MemoryWriteToolHandler struct {
	Store *Store
}

func (h *MemoryWriteToolHandler) Name() string { return "memory_write" }

func (h *MemoryWriteToolHandler) Risk() tool.RiskLevel { return tool.RiskLow }

func (h *MemoryWriteToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "memory_write",
		Description: "Write a key/value entry into user-level persistent memory.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"key":   map[string]any{"type": "string", "description": "Memory key"},
				"value": map[string]any{"type": "string", "description": "Memory value"},
			},
			"required": []any{"key", "value"},
		},
		RiskLevel:        tool.RiskLow,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *MemoryWriteToolHandler) Run(ctx context.Context, input map[string]any) tool.Result {
	key, _ := input["key"].(string)
	value, _ := input["value"].(string)
	rc, _ := run.RunContextFrom(ctx)
	if h.Store == nil {
		return tool.Error(tool.KindToolError, "MEMORY_UNAVAILABLE", "memory store not configured")
	}
	if err := h.Store.WriteMemory(rc.UserID, key, value); err != nil {
		return tool.Error(tool.KindToolError, "MEMORY_WRITE_FAILED", err.Error())
	}
	return tool.Success(map[string]any{"saved": true, "key": key, "scope": "user"})
}

// MemoryRecallToolHandler recalls session notes/todos and user memory.
type MemoryRecallToolHandler struct {
	Store *Store
}

func (h *MemoryRecallToolHandler) Name() string { return "memory_recall" }

func (h *MemoryRecallToolHandler) Risk() tool.RiskLevel { return tool.RiskLow }

func (h *MemoryRecallToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "memory_recall",
		Description: "Recall session notes, todos, and user-level persistent memory.",
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		RiskLevel:        tool.RiskLow,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *MemoryRecallToolHandler) Run(ctx context.Context, _ map[string]any) tool.Result {
	rc, _ := run.RunContextFrom(ctx)
	if h.Store == nil {
		return tool.Error(tool.KindToolError, "MEMORY_UNAVAILABLE", "memory store not configured")
	}
	notes, todos, memory, err := h.Store.Recall(rc.UserID, rc.SessionID)
	if err != nil {
		return tool.Error(tool.KindToolError, "MEMORY_RECALL_FAILED", err.Error())
	}
	return tool.Success(map[string]any{
		"userMemory": memory,
		"notes":      notes,
		"todos":      todos,
	})
}
