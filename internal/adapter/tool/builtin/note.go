package builtin

import (
	"context"

	"numen/internal/core/run"
	"numen/internal/core/tool"
)

// NoteStore persists session-scoped notes.
type NoteStore interface {
	WriteNote(userID, sessionID, content string) error
}

// NoteToolHandler saves a text note into session memory.
type NoteToolHandler struct {
	Store NoteStore
}

func (h *NoteToolHandler) Name() string { return "note" }

func (h *NoteToolHandler) Risk() tool.RiskLevel { return tool.RiskLow }

func (h *NoteToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "note",
		Description: "Save a text note to session-scoped memory.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"content": map[string]any{"type": "string", "description": "Note content to save"},
			},
			"required": []any{"content"},
		},
		RiskLevel:        tool.RiskLow,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *NoteToolHandler) Run(ctx context.Context, input map[string]any) tool.Result {
	content, _ := input["content"].(string)
	rc, _ := run.RunContextFrom(ctx)
	if h.Store == nil {
		return tool.Error(tool.KindToolError, "MEMORY_UNAVAILABLE", "note store not configured")
	}
	if err := h.Store.WriteNote(rc.UserID, rc.SessionID, content); err != nil {
		return tool.Error(tool.KindToolError, "NOTE_SAVE_FAILED", err.Error())
	}
	return tool.Success(map[string]any{"saved": true, "scope": "session"})
}
