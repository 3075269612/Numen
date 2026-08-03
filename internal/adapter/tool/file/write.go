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

// FileWriteToolHandler writes text files inside the workspace sandbox.
type FileWriteToolHandler struct {
	Policy sandbox.Policy
	Traces run.TraceStore
}

func (h *FileWriteToolHandler) Name() string { return "file_write" }

func (h *FileWriteToolHandler) Risk() tool.RiskLevel { return tool.RiskMedium }

func (h *FileWriteToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "file_write",
		Description: "Write a text file inside the workspace sandbox.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path":    map[string]any{"type": "string", "description": "Relative path inside baseDir"},
				"content": map[string]any{"type": "string", "description": "UTF-8 text content"},
			},
			"required": []any{"path", "content"},
		},
		RiskLevel:        tool.RiskMedium,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *FileWriteToolHandler) Run(ctx context.Context, input map[string]any) tool.Result {
	return h.run(ctx, input)
}

func (h *FileWriteToolHandler) run(ctx context.Context, input map[string]any) tool.Result {
	p, _ := input["path"].(string)
	content, _ := input["content"].(string)
	if p == "" {
		return tool.Error(tool.KindInvalid, "INVALID_PATH", "path is required")
	}
	if !utf8.ValidString(content) {
		return tool.Error(tool.KindInvalid, "ENCODING_UNSUPPORTED", "content is not valid UTF-8")
	}
	if !h.Policy.AllowsFormat(p) {
		return tool.Error(tool.KindInvalid, "FORMAT_DENIED", "write format not allowed")
	}
	if err := h.Policy.CheckWriteSize(int64(len(content))); err != nil {
		return tool.Error(tool.KindInvalid, "SIZE_LIMIT", err.Error())
	}
	target, err := sandbox.Resolve(h.Policy.BaseDir, p)
	if err != nil {
		h.trace(ctx, "sandbox_deny", p, "denied")
		return tool.Error(tool.KindDenied, "SANDBOX_ESCAPE", err.Error())
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return tool.Error(tool.KindToolError, "WRITE_FAILED", err.Error())
	}
	tmp, err := os.CreateTemp(dir, ".write-*")
	if err != nil {
		return tool.Error(tool.KindToolError, "WRITE_FAILED", err.Error())
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return tool.Error(tool.KindToolError, "WRITE_FAILED", err.Error())
	}
	if err := tmp.Close(); err != nil {
		return tool.Error(tool.KindToolError, "WRITE_FAILED", err.Error())
	}
	if err := os.Rename(tmpName, target); err != nil {
		return tool.Error(tool.KindToolError, "WRITE_FAILED", err.Error())
	}
	h.trace(ctx, "sandbox_allow", p, "allowed")
	return tool.Success(map[string]any{"path": filepath.ToSlash(target), "bytes": len(content)})
}

func (h *FileWriteToolHandler) trace(ctx context.Context, action, path, decision string) {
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
