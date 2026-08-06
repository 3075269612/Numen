package memory

import (
	"context"
	"time"

	"numen/internal/core/memory"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

// CoreMemoryWriteToolHandler writes role-scoped persistent memory through the core store.
type CoreMemoryWriteToolHandler struct {
	Store  memory.MemoryStore
	Traces run.TraceStore
	RoleID string
}

func (h *CoreMemoryWriteToolHandler) Name() string { return "memory_write" }

func (h *CoreMemoryWriteToolHandler) Risk() tool.RiskLevel { return tool.RiskLow }

func (h *CoreMemoryWriteToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "memory_write",
		Description: "Write a categorized memory fact for the current user and role.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"role":     map[string]any{"type": "string", "description": "Agent role id (defaults to handler role)"},
				"category": map[string]any{"type": "string", "enum": []any{"PROFILE", "PREFERENCE", "EVENT", "GOAL", "RELATIONSHIP", "SUMMARY"}},
				"content":  map[string]any{"type": "string", "description": "Memory content"},
			},
			"required": []any{"category", "content"},
		},
		RiskLevel:        tool.RiskLow,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *CoreMemoryWriteToolHandler) Run(ctx context.Context, input map[string]any) tool.Result {
	if h.Store == nil {
		return tool.Error(tool.KindToolError, "MEMORY_UNAVAILABLE", "memory store not configured")
	}
	rc, _ := run.RunContextFrom(ctx)
	category, _ := input["category"].(string)
	content, _ := input["content"].(string)
	role := h.RoleID
	if rc.RoleID != "" {
		role = rc.RoleID
	}
	if r, _ := input["role"].(string); r != "" {
		if r != role {
			return tool.Error(tool.KindDenied, "ROLE_BOUNDARY_VIOLATION", "role must match run context")
		}
	}
	cat, ok := memory.ParseMemoryCategory(category)
	if !ok {
		return tool.Error(tool.KindInvalid, "INVALID_MEMORY_CATEGORY", "invalid memory category")
	}
	traceID := run.NewTraceID()
	if h.Traces != nil {
		_ = h.Traces.Append(run.Trace{
			TraceID: traceID, RunID: rc.RunID, SessionID: rc.SessionID, UserID: rc.UserID,
			Kind: "memory", Action: "memory_write", Timestamp: timeNow(),
		})
	}
	res, err := h.Store.Write(memory.MemoryWriteRequest{
		UserID: rc.UserID, RoleID: role, Category: cat, Scope: memory.ScopeRole,
		Content: content, SourceSessionID: rc.SessionID, SourceTraceID: traceID, Confidence: 80,
	})
	if err != nil {
		return tool.Error(tool.KindToolError, "MEMORY_WRITE_FAILED", err.Error())
	}
	return tool.Success(map[string]any{
		"saved": true, "scope": "role", "role": role, "category": string(cat),
		"outcome": res.Outcome, "memoryId": res.MemoryID, "duplicateOf": res.DuplicateOf,
		"similarity": res.Similarity, "confidence": res.Confidence,
	})
}

// CoreMemoryRecallToolHandler retrieves memory for the current context.
type CoreMemoryRecallToolHandler struct {
	Store  memory.MemoryStore
	Search memory.HybridSearch
	Traces run.TraceStore
	RoleID string
	Legacy *Store
}

func (h *CoreMemoryRecallToolHandler) Name() string { return "memory_recall" }

func (h *CoreMemoryRecallToolHandler) Risk() tool.RiskLevel { return tool.RiskLow }

func (h *CoreMemoryRecallToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "memory_recall",
		Description: "Recall role-scoped memory facts for the current user.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query":    map[string]any{"type": "string", "description": "Keyword query"},
				"category": map[string]any{"type": "string", "enum": []any{"PROFILE", "PREFERENCE", "EVENT", "GOAL", "RELATIONSHIP", "SUMMARY"}},
				"role":     map[string]any{"type": "string", "description": "Agent role id"},
			},
		},
		RiskLevel:        tool.RiskLow,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *CoreMemoryRecallToolHandler) Run(ctx context.Context, input map[string]any) tool.Result {
	if h.Store == nil {
		return tool.Error(tool.KindToolError, "MEMORY_UNAVAILABLE", "memory store not configured")
	}
	rc, _ := run.RunContextFrom(ctx)
	role := h.RoleID
	if rc.RoleID != "" {
		role = rc.RoleID
	}
	if r, _ := input["role"].(string); r != "" {
		if r != role {
			return tool.Error(tool.KindDenied, "ROLE_BOUNDARY_VIOLATION", "role must match run context")
		}
	}
	var category memory.MemoryCategory
	if c, _ := input["category"].(string); c != "" {
		var ok bool
		category, ok = memory.ParseMemoryCategory(c)
		if !ok {
			return tool.Error(tool.KindInvalid, "INVALID_MEMORY_CATEGORY", "invalid memory category")
		}
	}
	query, _ := input["query"].(string)
	q := memory.MemorySearchQuery{UserID: rc.UserID, RoleID: role, Category: category, Query: query}
	var res memory.MemorySearchResult
	var err error
	if h.Search != nil {
		res, err = h.Search.Search(ctx, q)
	} else {
		res, err = h.Store.Search(q)
	}
	if err != nil {
		return tool.Error(tool.KindToolError, "MEMORY_RECALL_FAILED", err.Error())
	}
	data := map[string]any{"memories": res.Entries, "hits": res.Hits, "total": res.Total, "queryTraceId": res.QueryTraceID}
	if h.Legacy != nil {
		notes, todos, legacy, err := h.Legacy.Recall(rc.UserID, rc.SessionID)
		if err == nil {
			data["notes"] = notes
			data["todos"] = todos
			data["userMemory"] = legacy
		}
	}
	return tool.Success(data)
}

func timeNow() time.Time { return time.Now() }
