package httpapi

import (
	"errors"
	"net/http"

	adapterapproval "numen/internal/adapter/approval"
	"numen/internal/core/approval"
	"numen/internal/core/governance"
)

func (s *Server) handleApprovals(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireUserRoleIdentity(w, r)
	if !ok {
		return
	}
	if !s.ownsSession(w, r, id, id.SessionID) {
		return
	}
	status := r.URL.Query().Get("status")
	list, err := s.App.Approvals.List(status)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "tool_error", "APPROVAL_LIST_FAILED", err.Error())
		return
	}
	filtered := make([]approval.Request, 0, len(list))
	for _, a := range list {
		if a.UserID == id.UserID && a.SessionID == id.SessionID && normRole(a.RoleID) == id.RoleID {
			filtered = append(filtered, a)
		}
	}
	writeSuccess(w, http.StatusOK, map[string]any{"approvals": filtered})
}

func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireUserRoleIdentity(w, r)
	if !ok {
		return
	}
	if !s.ownsSession(w, r, id, id.SessionID) {
		return
	}
	s.decide(w, r, approval.StatusApproved, id)
}

func (s *Server) handleReject(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireUserRoleIdentity(w, r)
	if !ok {
		return
	}
	if !s.ownsSession(w, r, id, id.SessionID) {
		return
	}
	s.decide(w, r, approval.StatusRejected, id)
}

func (s *Server) decide(w http.ResponseWriter, r *http.Request, status approval.Status, id governance.Identity) {
	approvalID := r.PathValue("approvalId")
	by := r.URL.Query().Get("by")
	if by == "" {
		by = id.UserID
	}
	if by != id.UserID {
		writeError(w, http.StatusForbidden, "denied", "APPROVAL_DECIDER_MISMATCH", "approval decider must match request userId")
		return
	}
	req, err := adapterapproval.Decide(s.App.Approvals, s.App.Traces, approvalID, by, status, s.Now)
	if err != nil {
		runID := ""
		if existing, gerr := s.App.Approvals.Get(approvalID); gerr == nil {
			runID = existing.RunID
		}
		if errors.Is(err, adapterapproval.ErrApproverNotAllowed) {
			writeError(w, http.StatusForbidden, "denied", "APPROVER_NOT_ALLOWED", err.Error(), runID)
			return
		}
		writeError(w, http.StatusConflict, "conflict", "APPROVAL_DECIDE_FAILED", err.Error(), runID)
		return
	}
	writeSuccess(w, http.StatusOK, req)
}
