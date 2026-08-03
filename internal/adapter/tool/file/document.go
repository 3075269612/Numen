package file

import (
	"context"

	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
)

// DocumentWriteToolHandler is the high-risk document writer.
type DocumentWriteToolHandler struct {
	Policy sandbox.Policy
	Traces run.TraceStore
}

func (h *DocumentWriteToolHandler) Name() string { return "document_write" }

func (h *DocumentWriteToolHandler) Risk() tool.RiskLevel { return tool.RiskHigh }

func (h *DocumentWriteToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "document_write",
		Description: "Write a document inside the workspace sandbox (allowlisted formats only).",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path":    map[string]any{"type": "string", "description": "Relative document path inside baseDir"},
				"content": map[string]any{"type": "string", "description": "UTF-8 document content"},
			},
			"required": []any{"path", "content"},
		},
		RiskLevel:        tool.RiskHigh,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *DocumentWriteToolHandler) Run(ctx context.Context, input map[string]any) tool.Result {
	inner := &FileWriteToolHandler{Policy: h.Policy, Traces: h.Traces}
	return inner.run(ctx, input)
}
