package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	corectx "numen/internal/core/context"
	"numen/internal/core/governance"
)

func (s *Server) handleSessionGet(w http.ResponseWriter, r *http.Request) {
	if s.App.Sessions == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "SESSION_STORE_UNAVAILABLE", "session store not configured")
		return
	}
	sessionID := r.PathValue("sessionId")
	userID := r.URL.Query().Get("userId")
	roleID := r.URL.Query().Get("roleId")
	if !governance.ValidID(userID) {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "invalid userId")
		return
	}
	if !governance.ValidID(roleID) {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "invalid roleId")
		return
	}
	id := governance.Identity{UserID: userID, SessionID: sessionID, RoleID: roleID}
	if !s.ownsSession(w, r, id, sessionID) {
		return
	}
	session, err := s.App.Sessions.Get(sessionID)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "SESSION_NOT_FOUND", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, session)
}

func (s *Server) handleSessionList(w http.ResponseWriter, r *http.Request) {
	if s.App.Sessions == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "SESSION_STORE_UNAVAILABLE", "session store not configured")
		return
	}
	userID := r.URL.Query().Get("userId")
	roleID := r.URL.Query().Get("roleId")
	if !governance.ValidID(userID) {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "invalid userId")
		return
	}
	if !governance.ValidID(roleID) {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "invalid roleId")
		return
	}
	list, err := s.App.Sessions.ListByUser(userID)
	if err != nil {
		s.trace("context", "session_list_failed", map[string]any{"userId": userID, "error": err.Error()})
		writeError(w, http.StatusInternalServerError, "tool_error", "SESSION_LIST_FAILED", err.Error())
		return
	}
	s.trace("context", "session_list", map[string]any{"userId": userID, "count": len(list)})
	writeSuccess(w, http.StatusOK, map[string]any{"sessions": list})
}

func (s *Server) handleSessionMessages(w http.ResponseWriter, r *http.Request) {
	if s.App.Sessions == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "SESSION_STORE_UNAVAILABLE", "session store not configured")
		return
	}
	sessionID := r.PathValue("sessionId")
	userID := r.URL.Query().Get("userId")
	roleID := r.URL.Query().Get("roleId")
	if !governance.ValidID(userID) {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "invalid userId")
		return
	}
	if !governance.ValidID(roleID) {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "invalid roleId")
		return
	}
	id := governance.Identity{UserID: userID, SessionID: sessionID, RoleID: roleID}
	if !s.ownsSession(w, r, id, sessionID) {
		return
	}
	messages, err := s.App.Sessions.LoadMessages(sessionID)
	if err != nil {
		s.trace("context", "session_messages_failed", map[string]any{"sessionId": r.PathValue("sessionId"), "error": err.Error()})
		writeError(w, http.StatusNotFound, "not_found", "SESSION_NOT_FOUND", err.Error())
		return
	}
	if limit, _ := strconv.Atoi(r.URL.Query().Get("limit")); limit > 0 && len(messages) > limit {
		messages = messages[len(messages)-limit:]
	}
	s.trace("context", "session_messages", map[string]any{"sessionId": r.PathValue("sessionId"), "count": len(messages)})
	writeSuccess(w, http.StatusOK, map[string]any{"messages": messages})
}

func (s *Server) handleSessionAppend(w http.ResponseWriter, r *http.Request) {
	if s.App.Sessions == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "SESSION_STORE_UNAVAILABLE", "session store not configured")
		return
	}
	sessionID := r.PathValue("sessionId")
	userID := r.URL.Query().Get("userId")
	roleID := r.URL.Query().Get("roleId")
	if !governance.ValidID(userID) {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "invalid userId")
		return
	}
	if !governance.ValidID(roleID) {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "invalid roleId")
		return
	}
	id := governance.Identity{UserID: userID, SessionID: sessionID, RoleID: roleID}
	if !s.ownsSession(w, r, id, sessionID) {
		return
	}
	var m corectx.Message
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "BAD_BODY", err.Error())
		return
	}
	if err := corectx.ValidateMessage(m); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "MESSAGE_INVALID", err.Error())
		return
	}
	if err := s.App.Sessions.AppendMessage(sessionID, m); err != nil {
		s.trace("context", "session_append_failed", map[string]any{"sessionId": r.PathValue("sessionId"), "error": err.Error()})
		writeError(w, http.StatusNotFound, "not_found", "SESSION_NOT_FOUND", err.Error())
		return
	}
	s.trace("context", "session_message_appended", map[string]any{"sessionId": sessionID, "messageId": m.ID})
	writeSuccess(w, http.StatusCreated, m)
}

func (s *Server) handleSessionCheckpoints(w http.ResponseWriter, r *http.Request) {
	if s.App.Checkpoints == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "CHECKPOINT_STORE_UNAVAILABLE", "checkpoint store not configured")
		return
	}
	sessionID := r.PathValue("sessionId")
	userID := r.URL.Query().Get("userId")
	roleID := r.URL.Query().Get("roleId")
	if !governance.ValidID(userID) {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "invalid userId")
		return
	}
	if !governance.ValidID(roleID) {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "invalid roleId")
		return
	}
	id := governance.Identity{UserID: userID, SessionID: sessionID, RoleID: roleID}
	if !s.ownsSession(w, r, id, sessionID) {
		return
	}
	list, err := s.App.Checkpoints.ListBySession(sessionID)
	if err != nil {
		s.trace("context", "checkpoint_list_failed", map[string]any{"sessionId": sessionID, "error": err.Error()})
		writeError(w, http.StatusInternalServerError, "tool_error", "CHECKPOINT_LIST_FAILED", err.Error())
		return
	}
	s.trace("context", "checkpoint_list", map[string]any{"sessionId": sessionID, "count": len(list)})
	writeSuccess(w, http.StatusOK, map[string]any{"checkpoints": list})
}

func (s *Server) handleCheckpointGet(w http.ResponseWriter, r *http.Request) {
	if s.App.Checkpoints == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "CHECKPOINT_STORE_UNAVAILABLE", "checkpoint store not configured")
		return
	}
	userID := r.URL.Query().Get("userId")
	sessionID := r.URL.Query().Get("sessionId")
	roleID := r.URL.Query().Get("roleId")
	if !governance.ValidID(userID) {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "invalid userId")
		return
	}
	if !governance.ValidID(sessionID) || !governance.ValidID(roleID) {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "invalid sessionId or roleId")
		return
	}
	id := governance.Identity{UserID: userID, SessionID: sessionID, RoleID: roleID}
	c, err := s.App.Checkpoints.Get(r.PathValue("checkpointId"))
	if err != nil {
		s.trace("context", "checkpoint_get_failed", map[string]any{"checkpointId": r.PathValue("checkpointId"), "error": err.Error()})
		writeError(w, http.StatusNotFound, "not_found", "CHECKPOINT_NOT_FOUND", err.Error())
		return
	}
	if c.SessionID != id.SessionID {
		writeError(w, http.StatusForbidden, "denied", "IDENTITY_BOUNDARY", "request identity does not match checkpoint ownership")
		return
	}
	if !s.ownsSession(w, r, id, c.SessionID) {
		return
	}
	s.trace("context", "checkpoint_get", map[string]any{"checkpointId": r.PathValue("checkpointId")})
	writeSuccess(w, http.StatusOK, c)
}
