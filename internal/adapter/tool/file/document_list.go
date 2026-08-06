package file

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"time"

	"numen/internal/core/document"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
)

// DocumentListToolHandler lists documents inside the workspace sandbox.
type DocumentListToolHandler struct {
	Policy sandbox.Policy
	Traces run.TraceStore
}

func (h *DocumentListToolHandler) Name() string { return "document_list" }

func (h *DocumentListToolHandler) Risk() tool.RiskLevel { return tool.RiskMedium }

func (h *DocumentListToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "document_list",
		Description: "List documents inside the workspace sandbox.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{"type": "string", "description": "Relative directory inside baseDir (default .)"},
			},
		},
		RiskLevel:        tool.RiskMedium,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *DocumentListToolHandler) Run(ctx context.Context, input map[string]any) tool.Result {
	p, _ := input["path"].(string)
	if p == "" {
		p = "."
	}
	target, err := sandbox.Resolve(h.Policy.BaseDir, p)
	if err != nil {
		h.trace(ctx, "sandbox_deny", p, "denied")
		return tool.Error(tool.KindDenied, "SANDBOX_ESCAPE", err.Error())
	}
	info, err := os.Stat(target)
	if err != nil {
		return tool.Error(tool.KindToolError, "LIST_FAILED", err.Error())
	}
	if !info.IsDir() {
		return tool.Error(tool.KindInvalid, "NOT_DIRECTORY", "path is not a directory")
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		return tool.Error(tool.KindToolError, "LIST_FAILED", err.Error())
	}
	docs := make([]map[string]any, 0)
	for _, e := range entries {
		if e.IsDir() || !h.Policy.AllowsDocumentFormat(e.Name()) {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		docs = append(docs, map[string]any{
			"name":   e.Name(),
			"format": string(document.ParseFormat(filepath.Ext(e.Name()))),
			"size":   fi.Size(),
		})
	}
	sort.Slice(docs, func(i, j int) bool {
		return docs[i]["name"].(string) < docs[j]["name"].(string)
	})
	h.trace(ctx, "sandbox_allow", p, "allowed")
	return tool.Success(map[string]any{"path": filepath.ToSlash(target), "documents": docs})
}

func (h *DocumentListToolHandler) trace(ctx context.Context, action, path, decision string) {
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
