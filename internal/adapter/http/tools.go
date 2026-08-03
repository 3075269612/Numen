package httpapi

import (
	"net/http"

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
	var records []tool.ToolExecutionRecord
	var err error
	switch {
	case callID != "":
		var rec tool.ToolExecutionRecord
		rec, err = s.App.Executions.FindByCall(callID)
		if err == nil {
			records = []tool.ToolExecutionRecord{rec}
		}
	case runID != "":
		records, err = s.App.Executions.FindByRun(runID)
		if err == nil {
			records = filterRecords(records, sessionID, toolName)
		}
	case sessionID != "":
		records, err = s.App.Executions.FindBySession(sessionID)
		if err == nil {
			records = filterRecords(records, "", toolName)
		}
	case toolName != "":
		records, err = s.App.Executions.FindByTool(toolName)
	default:
		writeError(w, http.StatusBadRequest, "invalid", "FILTER_REQUIRED", "runId, sessionId, tool, or callId required")
		return
	}
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "EXECUTIONS_NOT_FOUND", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, map[string]any{"records": records})
}

func filterRecords(records []tool.ToolExecutionRecord, sessionID, toolName string) []tool.ToolExecutionRecord {
	out := make([]tool.ToolExecutionRecord, 0, len(records))
	for _, r := range records {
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
