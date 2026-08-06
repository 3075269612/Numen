package cli

import (
	"context"
	"time"

	"numen/internal/core/memory"
	"numen/internal/core/run"
)

// MemoryWrite writes one memory entry.
func (a *App) MemoryWrite(userID, roleID, category, content string) {
	if a.Memories == nil {
		Failure("tool_error", "MEMORY_UNAVAILABLE", "memory store not configured")
		return
	}
	cat, ok := memory.ParseMemoryCategory(category)
	if !ok {
		Failure("invalid", "INVALID_MEMORY_CATEGORY", "invalid memory category")
		return
	}
	traceID := run.NewTraceID()
	if a.Traces != nil {
		_ = a.Traces.Append(run.Trace{
			TraceID: traceID, RunID: "", SessionID: "", UserID: userID,
			Kind: "memory", Action: "memory_write", Timestamp: time.Now(),
		})
	}
	res, err := a.Memories.Write(memory.MemoryWriteRequest{
		UserID: userID, RoleID: roleID, Category: cat, Scope: memory.ScopeRole,
		Content: content, SourceTraceID: traceID, Confidence: 80,
	})
	if err != nil {
		Failure("tool_error", "MEMORY_WRITE_FAILED", errText(err))
		return
	}
	Success(map[string]any{
		"saved": true, "role": roleID, "category": string(cat),
		"outcome": res.Outcome, "memoryId": res.MemoryID, "duplicateOf": res.DuplicateOf,
		"similarity": res.Similarity, "confidence": res.Confidence,
	})
}

// MemoryRead reads one memory entry.
func (a *App) MemoryRead(userID, roleID, category, memoryID string) {
	if a.Memories == nil {
		Failure("tool_error", "MEMORY_UNAVAILABLE", "memory store not configured")
		return
	}
	entry, err := a.Memories.Read(userID, memoryID)
	if err != nil {
		a.trace("memory", "memory_read_failed", map[string]any{"userId": userID, "memoryId": memoryID, "error": errText(err)})
		Failure("not_found", "MEMORY_NOT_FOUND", errText(err))
		return
	}
	a.trace("memory", "memory_read", map[string]any{"userId": userID, "memoryId": memoryID})
	Success(entry)
}

// MemoryArchive archives one memory entry.
func (a *App) MemoryArchive(userID, memoryID string) {
	if a.Memories == nil {
		Failure("tool_error", "MEMORY_UNAVAILABLE", "memory store not configured")
		return
	}
	entry, err := a.Memories.Archive(userID, memoryID)
	if err != nil {
		a.trace("memory", "memory_archive_failed", map[string]any{"userId": userID, "memoryId": memoryID, "error": errText(err)})
		Failure("not_found", "MEMORY_NOT_FOUND", errText(err))
		return
	}
	a.trace("memory", "memory_archived", map[string]any{"userId": userID, "memoryId": memoryID})
	Success(entry)
}

// MemorySearch searches memory entries.
func (a *App) MemorySearch(userID, roleID, query, category string, limit int) {
	if a.Memories == nil {
		Failure("tool_error", "MEMORY_UNAVAILABLE", "memory store not configured")
		return
	}
	var cat memory.MemoryCategory
	if category != "" {
		var ok bool
		cat, ok = memory.ParseMemoryCategory(category)
		if !ok {
			Failure("invalid", "INVALID_MEMORY_CATEGORY", "invalid memory category")
			return
		}
	}
	q := memory.MemorySearchQuery{
		UserID: userID, RoleID: roleID, Category: cat, Query: query, Limit: limit,
	}
	var res memory.MemorySearchResult
	var err error
	if a.HybridSearch != nil {
		res, err = a.HybridSearch.Search(context.Background(), q)
	} else {
		res, err = a.Memories.Search(q)
	}
	if err != nil {
		a.trace("memory", "memory_search_failed", map[string]any{"userId": userID, "roleId": roleID, "error": errText(err)})
		Failure("tool_error", "MEMORY_SEARCH_FAILED", errText(err))
		return
	}
	a.trace("memory", "memory_search", map[string]any{"userId": userID, "roleId": roleID, "total": res.Total})
	Success(res)
}
