package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"numen/internal/core/agent"
	"numen/internal/core/governance"
)

type chatRequest struct {
	SessionID     string   `json:"sessionId"`
	UserID        string   `json:"userId"`
	RoleID        string   `json:"roleId"`
	Content       string   `json:"content"`
	Instructions  string   `json:"instructions,omitempty"`
	EnableTools   []string `json:"enableTools,omitempty"`
	MaxModelCalls int      `json:"maxModelCalls,omitempty"`
	MaxToolCalls  int      `json:"maxToolCalls,omitempty"`
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	if s.App.Runtime == nil {
		writeError(w, http.StatusInternalServerError, "invalid", "NOT_CONFIGURED", "agent runtime not configured")
		return
	}
	var body chatRequest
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
	res, err := s.App.Runtime.Chat(r.Context(), agent.ChatInput{
		SessionID:    body.SessionID,
		UserID:       body.UserID,
		RoleID:       body.RoleID,
		Content:      body.Content,
		Instructions: body.Instructions,
		EnabledTools: body.EnableTools,
		Budget:       agent.IterationBudget{MaxModelCalls: body.MaxModelCalls, MaxToolCalls: body.MaxToolCalls},
	})
	if err != nil {
		var ae *agent.Error
		if errors.As(err, &ae) {
			status := http.StatusBadRequest
			if ae.Code == agent.CodeRunActiveConflict || ae.Code == agent.CodeResumeInvalid {
				status = http.StatusConflict
			}
			if ae.Code == "SESSION_OWNERSHIP" {
				writeError(w, http.StatusForbidden, "denied", "IDENTITY_BOUNDARY", ae.Message, "", body.SessionID)
				return
			}
			writeError(w, status, "conflict", ae.Code, ae.Message, "", body.SessionID)
			return
		}
		writeError(w, http.StatusInternalServerError, "invalid", "CHAT_FAILED", err.Error(), "", body.SessionID)
		return
	}
	data := runView(res.Run, s.App.Mode)
	data["finalMessage"] = res.FinalMessage
	data["usage"] = res.Usage
	data["reliability"] = res.Reliability
	data["modelMetrics"] = res.ModelMetrics
	writeSuccess(w, http.StatusOK, data)
}
