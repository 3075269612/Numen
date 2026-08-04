package httpapi

import (
	"net/http"

	"numen/internal/core/run"
)

func (s *Server) handleReviewsList(w http.ResponseWriter, r *http.Request) {
	if s.App.Reviews == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "REVIEW_STORE_UNAVAILABLE", "review store not configured")
		return
	}
	runID := r.URL.Query().Get("runId")
	id, ok := s.requireQueryIdentity(w, r)
	if !ok {
		return
	}
	if !s.ownsRun(w, r, id, run.ID(runID)) {
		return
	}
	reviews, err := s.App.Reviews.ListByRun(runID)
	if err != nil {
		s.trace("review", "review_list_failed", map[string]any{"runId": r.URL.Query().Get("runId"), "error": err.Error()})
		writeError(w, http.StatusInternalServerError, "tool_error", "REVIEW_LIST_FAILED", err.Error())
		return
	}
	s.trace("review", "review_list", map[string]any{"runId": r.URL.Query().Get("runId"), "count": len(reviews)})
	writeSuccess(w, http.StatusOK, map[string]any{"reviews": reviews})
}
