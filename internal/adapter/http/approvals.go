package httpapi

import (
	"net/http"

	adapterapproval "numen/internal/adapter/approval"
	"numen/internal/core/approval"
)

func (s *Server) handleApprovals(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	list, err := s.App.Approvals.List(status)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "tool_error", "APPROVAL_LIST_FAILED", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, map[string]any{"approvals": list})
}

func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	s.decide(w, r, approval.StatusApproved)
}

func (s *Server) handleReject(w http.ResponseWriter, r *http.Request) {
	s.decide(w, r, approval.StatusRejected)
}

func (s *Server) decide(w http.ResponseWriter, r *http.Request, status approval.Status) {
	id := r.PathValue("approvalId")
	by := r.URL.Query().Get("by")
	if by == "" {
		by = "http_user"
	}
	req, err := adapterapproval.Decide(s.App.Approvals, s.App.Traces, id, by, status, s.Now)
	if err != nil {
		runID := ""
		if existing, gerr := s.App.Approvals.Get(id); gerr == nil {
			runID = existing.RunID
		}
		writeError(w, http.StatusConflict, "conflict", "APPROVAL_DECIDE_FAILED", err.Error(), runID)
		return
	}
	writeSuccess(w, http.StatusOK, req)
}
