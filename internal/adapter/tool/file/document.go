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

func (h *DocumentWriteToolHandler) Run(ctx context.Context, input map[string]any) tool.Result {
	inner := &FileWriteToolHandler{Policy: h.Policy, Traces: h.Traces}
	return inner.run(ctx, input)
}
