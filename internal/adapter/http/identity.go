package httpapi

import (
	"net/http"

	"numen/internal/core/governance"
	"numen/internal/core/run"
)

func defaultRole(roleID string) string {
	if roleID == "" {
		return "default"
	}
	return roleID
}

func normRole(roleID string) string { return defaultRole(roleID) }

func (s *Server) requireQueryIdentity(w http.ResponseWriter, r *http.Request) (governance.Identity, bool) {
	q := r.URL.Query()
	id := governance.Identity{
		UserID:    q.Get("userId"),
		SessionID: q.Get("sessionId"),
		RoleID:    q.Get("roleId"),
	}
	if err := id.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", err.Error())
		return governance.Identity{}, false
	}
	return id, true
}

func (s *Server) requireUserRoleIdentity(w http.ResponseWriter, r *http.Request) (governance.Identity, bool) {
	q := r.URL.Query()
	id := governance.Identity{
		UserID:    q.Get("userId"),
		SessionID: q.Get("sessionId"),
		RoleID:    q.Get("roleId"),
	}
	if err := id.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", err.Error())
		return governance.Identity{}, false
	}
	return id, true
}

func (s *Server) ownsRun(w http.ResponseWriter, r *http.Request, id governance.Identity, runID run.ID) bool {
	cur, err := s.App.Runs.Status(runID)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "RUN_NOT_FOUND", err.Error(), string(runID))
		return false
	}
	if cur.UserID != run.UserID(id.UserID) || cur.SessionID != run.SessionID(id.SessionID) || normRole(cur.RoleID) != id.RoleID {
		writeError(w, http.StatusForbidden, "denied", "IDENTITY_BOUNDARY", "request identity does not match run ownership", string(runID))
		return false
	}
	return true
}

func (s *Server) ownsSession(w http.ResponseWriter, r *http.Request, id governance.Identity, sessionID string) bool {
	if s.App.Sessions == nil {
		return true
	}
	cur, err := s.App.Sessions.Get(sessionID)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "SESSION_NOT_FOUND", err.Error(), "", sessionID)
		return false
	}
	if cur.UserID != id.UserID {
		writeError(w, http.StatusForbidden, "denied", "IDENTITY_BOUNDARY", "request identity does not match session ownership", "", sessionID)
		return false
	}
	return true
}

func filterTracesByIdentity(list []run.Trace, id governance.Identity) []run.Trace {
	out := make([]run.Trace, 0, len(list))
	for _, tr := range list {
		if tr.UserID == id.UserID && tr.SessionID == id.SessionID && normRole(tr.RoleID) == id.RoleID {
			out = append(out, tr)
		}
	}
	return out
}
