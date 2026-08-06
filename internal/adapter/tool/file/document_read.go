package file

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	filecodec "numen/internal/adapter/tool/file/codec"
	"numen/internal/core/document"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
)

// DocumentReadToolHandler reads documents inside the workspace sandbox.
type DocumentReadToolHandler struct {
	Policy sandbox.Policy
	Traces run.TraceStore
	Codecs document.Registry
}

func (h *DocumentReadToolHandler) Name() string { return "document_read" }

func (h *DocumentReadToolHandler) Risk() tool.RiskLevel { return tool.RiskMedium }

func (h *DocumentReadToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "document_read",
		Description: "Read a document inside the workspace sandbox (txt/md/csv/json/docx/xlsx).",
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
	if h.Codecs == nil {
		h.Codecs = filecodec.NewDefault()
	}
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
	format := document.ParseFormat(filepath.Ext(p))
	if !h.Policy.AllowsDocumentFormat(p) {
		return tool.Error(tool.KindInvalid, "FORMAT_DENIED", "document format not allowed")
	}
	if err := h.Policy.CheckReadSize(info.Size()); err != nil {
		return tool.Error(tool.KindInvalid, "SIZE_LIMIT", err.Error())
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return tool.Error(tool.KindToolError, "READ_FAILED", err.Error())
	}
	if isTextDocumentFormat(format) && (!h.Policy.AllowsEncoding("UTF-8") || !utf8.Valid(data)) {
		return tool.Error(tool.KindInvalid, "ENCODING_UNSUPPORTED", "document is not valid UTF-8")
	}
	codec, ok := h.Codecs.Codec(string(format))
	if !ok {
		return tool.Error(tool.KindInvalid, "FORMAT_DENIED", "document format not supported")
	}
	res, err := codec.Decode(string(format), data)
	if err != nil {
		h.traceDocument(ctx, run.EventDocumentParseFailed, p, string(format), err.Error())
		return tool.Error(tool.KindInvalid, "PARSE_FAILED", err.Error())
	}
	content := res.Content
	if res.Workbook != nil {
		b, merr := json.Marshal(res.Workbook)
		if merr != nil {
			h.traceDocument(ctx, run.EventDocumentParseFailed, p, string(format), merr.Error())
			return tool.Error(tool.KindToolError, "PARSE_FAILED", merr.Error())
		}
		content = string(b)
	}
	h.trace(ctx, "sandbox_allow", p, "allowed")
	return tool.Success(map[string]any{
		"path":    filepath.ToSlash(target),
		"format":  string(format),
		"size":    len(data),
		"content": content,
	})
}

func isTextDocumentFormat(f document.Format) bool {
	switch f {
	case document.FormatText, document.FormatMarkdown, document.FormatCSV, document.FormatJSON:
		return true
	default:
		return false
	}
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

func (h *DocumentReadToolHandler) traceDocument(ctx context.Context, event run.EventType, path, format, message string) {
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
