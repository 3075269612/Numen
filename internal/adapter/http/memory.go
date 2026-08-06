package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"numen/internal/core/governance"
	"numen/internal/core/memory"
)

func (s *Server) handleMemoriesSearch(w http.ResponseWriter, r *http.Request) {
	if s.App.Memories == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "MEMORY_UNAVAILABLE", "memory store not configured")
		return
	}
	q := r.URL.Query()
	id, ok := s.requireUserRoleIdentity(w, r)
	if !ok {
		return
	}
	if !s.ownsSession(w, r, id, id.SessionID) {
		return
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	query := memory.MemorySearchQuery{
		UserID:   id.UserID,
		RoleID:   id.RoleID,
		Category: memory.MemoryCategory(q.Get("category")),
		Query:    q.Get("query"),
		Limit:    limit,
	}
	var res memory.MemorySearchResult
	var err error
	if s.App.HybridSearch != nil {
		res, err = s.App.HybridSearch.Search(r.Context(), query)
	} else {
		res, err = s.App.Memories.Search(query)
	}
	if err != nil {
		s.trace("memory", "memory_search_failed", map[string]any{"userId": q.Get("userId"), "roleId": q.Get("role"), "error": err.Error()})
		writeError(w, http.StatusBadRequest, "invalid", "MEMORY_SEARCH_FAILED", err.Error())
		return
	}
	s.trace("memory", "memory_search", map[string]any{"userId": q.Get("userId"), "roleId": q.Get("role"), "total": res.Total})
	writeSuccess(w, http.StatusOK, res)
}

func (s *Server) handleMemoryWrite(w http.ResponseWriter, r *http.Request) {
	if s.App.Memories == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "MEMORY_UNAVAILABLE", "memory store not configured")
		return
	}
	var body struct {
		UserID          string `json:"userId"`
		RoleID          string `json:"roleId"`
		Category        string `json:"category"`
		Content         string `json:"content"`
		SourceSessionID string `json:"sourceSessionId"`
		SourceMessageID string `json:"sourceMessageId"`
		SourceTraceID   string `json:"sourceTraceId"`
		Confidence      int    `json:"confidence"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "BAD_BODY", err.Error())
		return
	}
	cat, ok := memory.ParseMemoryCategory(body.Category)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid", "INVALID_MEMORY_CATEGORY", "invalid memory category")
		return
	}
	if body.SourceTraceID == "" {
		writeError(w, http.StatusBadRequest, "invalid", "SOURCE_TRACE_MISSING", "sourceTraceId required")
		return
	}
	if body.RoleID == "" || body.SourceSessionID == "" {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "roleId and sourceSessionId required")
		return
	}
	id := governance.Identity{UserID: body.UserID, SessionID: body.SourceSessionID, RoleID: body.RoleID}
	if err := id.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", err.Error())
		return
	}
	if !s.ownsSession(w, r, id, id.SessionID) {
		return
	}
	res, err := s.App.Memories.Write(memory.MemoryWriteRequest{
		UserID: id.UserID, RoleID: id.RoleID, Category: cat, Scope: memory.ScopeRole,
		Content: body.Content, SourceSessionID: body.SourceSessionID, SourceMessageID: body.SourceMessageID,
		SourceTraceID: body.SourceTraceID, Confidence: body.Confidence,
	})
	if err != nil {
		s.trace("memory", "memory_write_failed", map[string]any{"userId": body.UserID, "error": err.Error()})
		writeError(w, http.StatusBadRequest, "invalid", "MEMORY_WRITE_REJECTED", err.Error())
		return
	}
	s.trace("memory", "memory_written", map[string]any{"userId": body.UserID, "memoryId": res.MemoryID, "duplicateOf": res.DuplicateOf})
	writeSuccess(w, http.StatusCreated, res)
}

func (s *Server) handleMemoryArchive(w http.ResponseWriter, r *http.Request) {
	if s.App.Memories == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "MEMORY_UNAVAILABLE", "memory store not configured")
		return
	}
	q := r.URL.Query()
	id, ok := s.requireUserRoleIdentity(w, r)
	if !ok {
		return
	}
	if !s.ownsSession(w, r, id, id.SessionID) {
		return
	}
	entry, err := s.App.Memories.Archive(id.UserID, r.PathValue("memoryId"))
	if err != nil {
		s.trace("memory", "memory_archive_failed", map[string]any{"userId": q.Get("userId"), "memoryId": r.PathValue("memoryId"), "error": err.Error()})
		writeError(w, http.StatusNotFound, "not_found", "MEMORY_NOT_FOUND", err.Error())
		return
	}
	s.trace("memory", "memory_archived", map[string]any{"userId": q.Get("userId"), "memoryId": r.PathValue("memoryId")})
	writeSuccess(w, http.StatusOK, entry)
}
