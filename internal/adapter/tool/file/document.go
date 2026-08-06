package file

import (
	"context"
	"os"
	"path/filepath"
	"time"

	filecodec "numen/internal/adapter/tool/file/codec"
	"numen/internal/core/document"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
)

// DocumentWriteToolHandler is the high-risk document writer.
type DocumentWriteToolHandler struct {
	Policy sandbox.Policy
	Traces run.TraceStore
	Codecs document.Registry
}

func (h *DocumentWriteToolHandler) Name() string { return "document_write" }

func (h *DocumentWriteToolHandler) Risk() tool.RiskLevel { return tool.RiskHigh }

func (h *DocumentWriteToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "document_write",
		Description: "Write a document inside the workspace sandbox (txt/md/csv/json/docx/xlsx).",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path":    map[string]any{"type": "string", "description": "Relative document path inside baseDir"},
				"content": map[string]any{"type": "string", "description": "UTF-8 content: text, Markdown, or xlsx workbook JSON"},
			},
			"required": []any{"path", "content"},
		},
		RiskLevel:        tool.RiskHigh,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *DocumentWriteToolHandler) Run(ctx context.Context, input map[string]any) tool.Result {
	if h.Codecs == nil {
		h.Codecs = filecodec.NewDefault()
	}
	p, _ := input["path"].(string)
	content, _ := input["content"].(string)
	if p == "" {
		return tool.Error(tool.KindInvalid, "INVALID_PATH", "path is required")
	}
	format := document.ParseFormat(filepath.Ext(p))
	if !h.Policy.AllowsDocumentFormat(p) {
		return tool.Error(tool.KindInvalid, "FORMAT_DENIED", "document format not allowed")
	}
	codec, ok := h.Codecs.Codec(string(format))
	if !ok {
		return tool.Error(tool.KindInvalid, "FORMAT_DENIED", "document format not supported")
	}
	data, err := codec.Encode(string(format), content)
	if err != nil {
		h.traceDocument(ctx, run.EventDocumentParseFailed, p, string(format), err.Error())
		return tool.Error(tool.KindInvalid, "PARSE_FAILED", err.Error())
	}
	if err := h.Policy.CheckWriteSize(int64(len(data))); err != nil {
		return tool.Error(tool.KindInvalid, "SIZE_LIMIT", err.Error())
	}
	target, err := sandbox.ResolveCreate(h.Policy.BaseDir, p)
	if err != nil {
		h.trace(ctx, "sandbox_deny", p, "denied")
		return tool.Error(tool.KindDenied, "SANDBOX_ESCAPE", err.Error())
	}
	if err := writeAtomic(filepath.Dir(target), target, data); err != nil {
		return tool.Error(tool.KindToolError, "WRITE_FAILED", err.Error())
	}
	h.trace(ctx, "sandbox_allow", p, "allowed")
	h.traceDocument(ctx, run.EventDocumentWriteCompleted, p, string(format), "")
	return tool.Success(map[string]any{
		"path":   filepath.ToSlash(target),
		"format": string(format),
		"bytes":  len(data),
	})
}

func writeAtomic(dir, target string, data []byte) error {
	tmp, err := os.CreateTemp(dir, ".write-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, target)
}

func (h *DocumentWriteToolHandler) trace(ctx context.Context, action, path, decision string) {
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

func (h *DocumentWriteToolHandler) traceDocument(ctx context.Context, event run.EventType, path, format, message string) {
	if h.Traces == nil {
		return
	}
	rc, _ := run.RunContextFrom(ctx)
	_ = h.Traces.Append(run.Trace{
		TraceID:   run.NewTraceID(),
		RunID:     rc.RunID,
		SessionID: rc.SessionID,
		UserID:    rc.UserID,
		EventType: event,
		Kind:      "document",
		Action:    string(event),
		Detail:    map[string]any{"path": path, "format": format, "error": message},
		Timestamp: time.Now(),
	})
}
