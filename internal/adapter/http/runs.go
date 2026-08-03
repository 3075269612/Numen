package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"numen/internal/core/run"
	"numen/internal/core/tool"
)

type startRequest struct {
	SessionID   string      `json:"sessionId"`
	UserID      string      `json:"userId"`
	Timeout     string      `json:"timeout"`
	ToolTimeout string      `json:"toolTimeout"`
	Tools       []tool.Call `json:"tools"`
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	var body startRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "BAD_BODY", err.Error())
		return
	}
	if body.SessionID == "" || body.UserID == "" {
		writeError(w, http.StatusBadRequest, "invalid", "CONTEXT_REQUIRED", "sessionId and userId required")
		return
	}
	var rt, tt time.Duration
	var err error
	if body.Timeout != "" {
		if rt, err = time.ParseDuration(body.Timeout); err != nil {
			writeError(w, http.StatusBadRequest, "invalid", "INVALID_TIMEOUT", err.Error())
			return
		}
	}
	if body.ToolTimeout != "" {
		if tt, err = time.ParseDuration(body.ToolTimeout); err != nil {
			writeError(w, http.StatusBadRequest, "invalid", "INVALID_TOOL_TIMEOUT", err.Error())
			return
		}
	}
	for _, c := range body.Tools {
		if c.ToolName == "" {
			writeError(w, http.StatusBadRequest, "invalid", "INVALID_TOOL", "toolName required")
			return
		}
		if s.App.Registry != nil {
			if _, ok := s.App.Registry.Get(c.ToolName); !ok {
				writeError(w, http.StatusBadRequest, "invalid", "UNKNOWN_TOOL", "unknown tool "+c.ToolName)
				return
			}
		}
		switch c.ToolName {
		case "read_file", "write_file", "document_write":
			p, _ := c.Input["path"].(string)
			if p == "" {
				writeError(w, http.StatusBadRequest, "invalid", "INVALID_TOOL_INPUT", "path is required for "+c.ToolName)
				return
			}
		}
		if c.ToolName == "write_file" || c.ToolName == "document_write" {
			if _, ok := c.Input["content"].(string); !ok {
				writeError(w, http.StatusBadRequest, "invalid", "INVALID_TOOL_INPUT", "content is required for "+c.ToolName)
				return
			}
		}
	}
	started, err := s.App.Runs.Start(r.Context(), run.SessionID(body.SessionID), run.UserID(body.UserID), rt, tt, body.Tools)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "START_FAILED", err.Error())
		return
	}
	writeSuccess(w, http.StatusCreated, map[string]any{
		"runId":     started.RunID,
		"sessionId": started.SessionID,
		"userId":    started.UserID,
		"status":    started.Status,
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	cur, err := s.App.Runs.Status(run.ID(r.PathValue("runId")))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "RUN_NOT_FOUND", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, runView(cur, s.App.Mode))
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	cur, err := s.App.Runs.Cancel(run.ID(r.PathValue("runId")))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "RUN_NOT_FOUND", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, runView(cur, s.App.Mode))
}

func runView(r run.Run, mode string) map[string]any {
	recovery := "process-scoped"
	if mode == "file" {
		recovery = "persisted across restarts"
	}
	return map[string]any{
		"runId":       r.RunID,
		"sessionId":   r.SessionID,
		"userId":      r.UserID,
		"status":      r.Status,
		"startedAt":   r.StartedAt,
		"endedAt":     r.EndedAt,
		"result":      r.Result,
		"storageMode": mode,
		"recovery":    recovery,
		"toolCalls":   r.ToolCalls,
	}
}
