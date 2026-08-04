package httpapi

import (
	"net/http"
	"strconv"

	"numen/internal/core/governance"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

func (s *Server) handleTools(w http.ResponseWriter, r *http.Request) {
	if s.App.Registry == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "REGISTRY_UNAVAILABLE", "tool registry not configured")
		return
	}
	q := r.URL.Query()
	defs := tool.ListAvailable(
		s.App.Registry.ListDefinitions(),
		q.Get("userId"),
		q.Get("sessionId"),
		q.Get("runId"),
		q["enableTools"],
		s.App.Enablement,
	)
	writeSuccess(w, http.StatusOK, map[string]any{"tools": defs})
}

func (s *Server) handleToolExecutions(w http.ResponseWriter, r *http.Request) {
	if s.App.Executions == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "EXECUTIONS_UNAVAILABLE", "execution store not configured")
		return
	}
	q := r.URL.Query()
	runID := q.Get("runId")
	sessionID := q.Get("sessionId")
	toolName := q.Get("tool")
	callID := q.Get("callId")
	id, ok := s.requireQueryIdentity(w, r)
	if !ok {
		return
	}
	if runID != "" && !s.ownsRun(w, r, id, run.ID(runID)) {
		return
	}
	if sessionID != "" && !s.ownsSession(w, r, id, sessionID) {
		return
	}
	execQuery, err := toolExecQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "PAGINATION_INVALID", err.Error())
		return
	}
	var records []tool.ToolExecutionRecord
	switch {
	case callID != "":
		var rec tool.ToolExecutionRecord
		rec, err = s.App.Executions.FindByCall(callID)
		if err == nil {
			records = []tool.ToolExecutionRecord{rec}
			records = filterRecords(records, id, "", "")
		}
	case runID != "":
		records, err = s.App.Executions.FindByRun(runID)
		if err == nil {
			records = filterRecords(records, id, sessionID, toolName)
		}
	case sessionID != "":
		records, err = s.App.Executions.FindBySession(sessionID)
		if err == nil {
			records = filterRecords(records, id, "", toolName)
		}
	case toolName != "":
		records, err = s.App.Executions.FindByTool(toolName)
		if err == nil {
			records = filterRecords(records, id, "", "")
		}
	default:
		writeError(w, http.StatusBadRequest, "invalid", "FILTER_REQUIRED", "runId, sessionId, tool, or callId required")
		return
	}
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "EXECUTIONS_NOT_FOUND", err.Error())
		return
	}
	page := tool.PageToolRecords(records, execQuery)
	writeSuccess(w, http.StatusOK, map[string]any{"records": page.Items, "page": page.Page, "pageSize": page.PageSize, "total": page.Total})
}

func filterRecords(records []tool.ToolExecutionRecord, id governance.Identity, sessionID, toolName string) []tool.ToolExecutionRecord {
	out := make([]tool.ToolExecutionRecord, 0, len(records))
	for _, r := range records {
		if r.UserID != id.UserID || normRole(r.RoleID) != id.RoleID {
			continue
		}
		if sessionID != "" && r.SessionID != sessionID {
			continue
		}
		if toolName != "" && r.ToolName != toolName {
			continue
		}
		out = append(out, r)
	}
	return out
}

func toolExecQuery(r *http.Request) (tool.ToolQuery, error) {
	q := r.URL.Query()
	page := 1
	pageSize := 100
	var err error
	if v := q.Get("page"); v != "" {
		if page, err = strconv.Atoi(v); err != nil || page < 1 {
			return tool.ToolQuery{}, errInvalidPagination("page")
		}
	}
	if v := q.Get("pageSize"); v != "" {
		if pageSize, err = strconv.Atoi(v); err != nil || pageSize < 1 || pageSize > 500 {
			return tool.ToolQuery{}, errInvalidPagination("pageSize")
		}
	}
	return tool.ToolQuery{Page: page, PageSize: pageSize}, nil
}
