package httpapi

import "net/http"

func (s *Server) handleRunTraces(w http.ResponseWriter, r *http.Request) {
	runID := r.PathValue("runId")
	list, err := s.App.Traces.ListByRun(runID)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "TRACE_NOT_FOUND", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, map[string]any{"runId": runID, "traces": list})
}

func (s *Server) handleTrace(w http.ResponseWriter, r *http.Request) {
	t, err := s.App.Traces.Get(r.PathValue("traceId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "TRACE_NOT_FOUND", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, t)
}
