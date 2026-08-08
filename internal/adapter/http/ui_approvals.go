package httpapi

import (
	"errors"
	"net/http"

	adapterapproval "numen/internal/adapter/approval"
	"numen/internal/core/approval"
)

func (s *Server) handleUIApprovals(w http.ResponseWriter, r *http.Request) {
	if s.App.Approvals == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "APPROVAL_UNAVAILABLE", "approval store not configured")
		return
	}
	lt, ok := uiIdentityFrom(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "denied", "TOKEN_REQUIRED", "missing authenticated identity")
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
		if lt.Operator {
			filtered = append(filtered, a)
			continue
		}
		if a.UserID == lt.UserID {
			filtered = append(filtered, a)
		}
	}
	writeSuccess(w, http.StatusOK, map[string]any{"approvals": filtered})
}

func (s *Server) handleUIApprove(w http.ResponseWriter, r *http.Request) {
	s.decideUI(w, r, approval.StatusApproved)
}

func (s *Server) handleUIReject(w http.ResponseWriter, r *http.Request) {
	s.decideUI(w, r, approval.StatusRejected)
}

func (s *Server) decideUI(w http.ResponseWriter, r *http.Request, status approval.Status) {
	lt, ok := uiIdentityFrom(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "denied", "TOKEN_REQUIRED", "missing authenticated identity")
		return
	}
	approvalID := r.PathValue("approvalId")
	req, err := adapterapproval.Decide(s.App.Approvals, s.App.Traces, approvalID, lt.UserID, status, s.Now)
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
