package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	corectx "numen/internal/core/context"
	"numen/internal/core/governance"
)

func (s *Server) handleUISessionCreate(w http.ResponseWriter, r *http.Request) {
	if s.App.Sessions == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "SESSION_STORE_UNAVAILABLE", "session store not configured")
		return
	}
	lt, ok := uiIdentityFrom(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "denied", "TOKEN_REQUIRED", "missing authenticated identity")
		return
	}
	var body struct {
		SessionID string `json:"sessionId"`
		RoleID    string `json:"roleId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "BAD_BODY", err.Error())
		return
	}
	sessionID := body.SessionID
	if sessionID == "" {
		sessionID = fmt.Sprintf("s-%d", time.Now().UnixNano())
	}
	roleID := body.RoleID
	if roleID == "" {
		roleID = lt.DefaultRoleID
	}
	if roleID == "" {
		roleID = "default"
	}
	if !governance.ValidID(sessionID) || !governance.ValidID(roleID) {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "invalid sessionId or roleId")
		return
	}
	session := corectx.Session{
		SessionID: sessionID,
		UserID:    lt.UserID,
		CreatedAt: time.Now(),
	}
	if err := s.App.Sessions.Create(session); err != nil {
		writeError(w, http.StatusConflict, "conflict", "SESSION_CREATE_FAILED", err.Error())
		return
	}
	writeSuccess(w, http.StatusCreated, map[string]any{
		"sessionId": sessionID,
		"userId":    lt.UserID,
		"roleId":    roleID,
	})
}
