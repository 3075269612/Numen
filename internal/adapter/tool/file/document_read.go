package file

import (
	"context"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
)

// DocumentReadToolHandler reads documents inside the workspace sandbox.
type DocumentReadToolHandler struct {
	Policy sandbox.Policy
	Traces run.TraceStore
}

func (h *DocumentReadToolHandler) Name() string { return "document_read" }

func (h *DocumentReadToolHandler) Risk() tool.RiskLevel { return tool.RiskMedium }

func (h *DocumentReadToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "document_read",
		Description: "Read a document inside the workspace sandbox.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{"type": "string", "description": "Relative document path inside baseDir"},
			},
			"required": []any{"path"},
		},
		RiskLevel:        tool.RiskMedium,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *DocumentReadToolHandler) Run(ctx context.Context, input map[string]any) tool.Result {
	p, _ := input["path"].(string)
	if p == "" {
		return tool.Error(tool.KindInvalid, "INVALID_PATH", "path is required")
	}
	target, err := sandbox.Resolve(h.Policy.BaseDir, p)
	if err != nil {
		h.trace(ctx, "sandbox_deny", p, "denied")
		return tool.Error(tool.KindDenied, "SANDBOX_ESCAPE", err.Error())
	}
	info, err := os.Stat(target)
	if err != nil {
		return tool.Error(tool.KindToolError, "READ_FAILED", err.Error())
	}
	if info.IsDir() {
		return tool.Error(tool.KindInvalid, "IS_DIRECTORY", "path is a directory")
	}
	if !h.Policy.AllowsFormat(p) {
		return tool.Error(tool.KindInvalid, "FORMAT_DENIED", "document format not allowed")
	}
	if err := h.Policy.CheckReadSize(info.Size()); err != nil {
		return tool.Error(tool.KindInvalid, "SIZE_LIMIT", err.Error())
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return tool.Error(tool.KindToolError, "READ_FAILED", err.Error())
	}
	if !h.Policy.AllowsEncoding("UTF-8") || !utf8.Valid(data) {
		return tool.Error(tool.KindInvalid, "ENCODING_UNSUPPORTED", "document is not valid UTF-8")
	}
	h.trace(ctx, "sandbox_allow", p, "allowed")
	return tool.Success(map[string]any{
		"path":    filepath.ToSlash(target),
		"size":    len(data),
		"content": string(data),
	})
}

func (h *DocumentReadToolHandler) trace(ctx context.Context, action, path, decision string) {
	if h.Traces == nil {
		return
	}
	rc, _ := run.RunContextFrom(ctx)
	_ = h.Traces.Append(run.Trace{
		TraceID:   run.NewTraceID(),
		RunID:     rc.RunID,
		SessionID: rc.SessionID,
		UserID:    rc.UserID,
		Kind:      "permission",
		Action:    action,
		Detail:    map[string]any{"path": path, "decision": decision},
		Timestamp: time.Now(),
	})
}
