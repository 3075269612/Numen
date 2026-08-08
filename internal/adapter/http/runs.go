package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	corectx "numen/internal/core/context"
	"numen/internal/core/governance"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

type startRequest struct {
	SessionID   string      `json:"sessionId"`
	UserID      string      `json:"userId"`
	RoleID      string      `json:"roleId"`
	Timeout     string      `json:"timeout"`
	ToolTimeout string      `json:"toolTimeout"`
	EnableTools []string    `json:"enableTools,omitempty"`
	Tools       []tool.Call `json:"tools"`
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	var body startRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "BAD_BODY", err.Error())
		return
	}
	if body.SessionID == "" || body.UserID == "" {
		writeError(w, http.StatusBadRequest, "invalid", "CONTEXT_REQUIRED", "sessionId and userId required", "", body.SessionID)
		return
	}
	if body.RoleID == "" {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "roleId required", "", body.SessionID)
		return
	}
	id := governance.Identity{UserID: body.UserID, SessionID: body.SessionID, RoleID: body.RoleID}
	if err := id.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", err.Error(), "", body.SessionID)
		return
	}
	var rt, tt time.Duration
	var err error
	if body.Timeout != "" {
		if rt, err = time.ParseDuration(body.Timeout); err != nil {
			writeError(w, http.StatusBadRequest, "invalid", "INVALID_TIMEOUT", err.Error(), "", body.SessionID)
			return
		}
	}
	if body.ToolTimeout != "" {
		if tt, err = time.ParseDuration(body.ToolTimeout); err != nil {
			writeError(w, http.StatusBadRequest, "invalid", "INVALID_TOOL_TIMEOUT", err.Error(), "", body.SessionID)
			return
		}
	}
	for _, c := range body.Tools {
		if c.ToolName == "" {
			writeError(w, http.StatusBadRequest, "invalid", "INVALID_TOOL", "toolName required", "", body.SessionID)
			return
		}
		if s.App.Registry != nil {
			def, ok := s.App.Registry.Definition(c.ToolName)
			if !ok {
				writeError(w, http.StatusBadRequest, "invalid", "UNKNOWN_TOOL", "unknown tool "+c.ToolName, "", body.SessionID)
				return
			}
			if c.Input == nil {
				c.Input = map[string]any{}
			}
			if err := tool.ValidateInput(def.InputSchema, c.Input); err != nil {
				writeError(w, http.StatusBadRequest, "invalid", "INVALID_TOOL_INPUT", err.Error(), "", body.SessionID)
				return
			}
		}
	}
	if s.App.Sessions != nil {
		cur, err := s.App.Sessions.Get(body.SessionID)
		if err == nil {
			if cur.UserID != body.UserID {
				writeError(w, http.StatusForbidden, "denied", "IDENTITY_BOUNDARY", "session does not belong to request user", "", body.SessionID)
				return
			}
		} else if errors.Is(err, corectx.ErrNotFound) {
			_ = s.App.Sessions.Create(corectx.Session{SessionID: body.SessionID, UserID: body.UserID, CreatedAt: time.Now()})
		} else {
			writeError(w, http.StatusInternalServerError, "tool_error", "SESSION_CHECK_FAILED", err.Error(), "", body.SessionID)
			return
		}
	}
	started, err := s.App.Runs.StartWithIdentityEntry(r.Context(), run.SessionID(body.SessionID), run.UserID(body.UserID), body.RoleID, rt, tt, body.EnableTools, body.Tools, requestEntry(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "START_FAILED", err.Error(), "", body.SessionID)
		return
	}
	writeSuccess(w, http.StatusCreated, map[string]any{
		"runId":     started.RunID,
		"sessionId": started.SessionID,
		"userId":    started.UserID,
		"roleId":    started.RoleID,
		"status":    started.Status,
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireQueryIdentity(w, r)
	if !ok {
		return
	}
	if !s.ownsRun(w, r, id, run.ID(r.PathValue("runId"))) {
		return
	}
	cur, err := s.App.Runs.Status(run.ID(r.PathValue("runId")))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "RUN_NOT_FOUND", err.Error(), r.PathValue("runId"))
		return
	}
	writeSuccess(w, http.StatusOK, runView(cur, s.App.Mode))
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireQueryIdentity(w, r)
	if !ok {
		return
	}
	if !s.ownsRun(w, r, id, run.ID(r.PathValue("runId"))) {
		return
	}
	if s.App.Runtime != nil {
		if err := s.App.Runtime.Cancel(run.ID(r.PathValue("runId"))); err == nil {
			cur, gerr := s.App.Runs.Status(run.ID(r.PathValue("runId")))
			if gerr == nil {
				writeSuccess(w, http.StatusOK, runView(cur, s.App.Mode))
				return
			}
		}
	}
	cur, err := s.App.Runs.Cancel(run.ID(r.PathValue("runId")))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "RUN_NOT_FOUND", err.Error(), r.PathValue("runId"))
		return
	}
	writeSuccess(w, http.StatusOK, runView(cur, s.App.Mode))
}

func (s *Server) handleInterrupt(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireQueryIdentity(w, r)
	if !ok {
		return
	}
	if !s.ownsRun(w, r, id, run.ID(r.PathValue("runId"))) {
		return
	}
	if s.App.Runtime != nil {
		if err := s.App.Runtime.Interrupt(run.ID(r.PathValue("runId"))); err == nil {
			cur, gerr := s.App.Runs.Status(run.ID(r.PathValue("runId")))
			if gerr == nil {
				writeSuccess(w, http.StatusOK, runView(cur, s.App.Mode))
				return
			}
		}
	}
	cur, err := s.App.Runs.Interrupt(run.ID(r.PathValue("runId")))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "RUN_NOT_FOUND", err.Error(), r.PathValue("runId"))
		return
	}
	writeSuccess(w, http.StatusOK, runView(cur, s.App.Mode))
}

type resumeRequest struct {
	Instructions string `json:"instructions,omitempty"`
}

func (s *Server) handleResume(w http.ResponseWriter, r *http.Request) {
	if s.App.Runtime == nil {
		writeError(w, http.StatusInternalServerError, "invalid", "NOT_CONFIGURED", "agent runtime not configured")
		return
	}
	id, ok := s.requireQueryIdentity(w, r)
	if !ok {
		return
	}
	if !s.ownsRun(w, r, id, run.ID(r.PathValue("runId"))) {
		return
	}
	var body resumeRequest
	_ = json.NewDecoder(r.Body).Decode(&body)
	res, err := s.App.Runtime.Resume(r.Context(), run.ID(r.PathValue("runId")), body.Instructions)
	if err != nil {
		writeError(w, http.StatusConflict, "conflict", "RESUME_INVALID", err.Error(), r.PathValue("runId"))
		return
	}
	writeSuccess(w, http.StatusCreated, runView(res.Run, s.App.Mode))
}

func runView(r run.Run, mode string) map[string]any {
	recovery := "process-scoped"
	if mode == "file" {
		recovery = "persisted across restarts"
	}
	return map[string]any{
		"runId":            r.RunID,
		"sessionId":        r.SessionID,
		"userId":           r.UserID,
		"roleId":           r.RoleID,
		"status":           r.Status,
		"startedAt":        r.StartedAt,
		"endedAt":          r.EndedAt,
		"result":           r.Result,
		"stage":            r.Stage,
		"modelCallCount":   r.ModelCallCount,
		"toolCallCount":    r.ToolCallCount,
		"maxModelCalls":    r.MaxModelCalls,
		"maxToolCalls":     r.MaxToolCalls,
		"resumedFromRunId": r.ResumedFromRunID,
		"modelMetrics":     r.ModelMetrics,
		"storageMode":      mode,
		"recovery":         recovery,
		"toolCalls":        r.ToolCalls,
	}
}
