package httpapi

import (
	"net/http"
	"strconv"

	"numen/internal/core/run"
)

func (s *Server) handleRunTraces(w http.ResponseWriter, r *http.Request) {
	runID := r.PathValue("runId")
	query, err := traceQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "PAGINATION_INVALID", err.Error())
		return
	}
	list, err := s.App.Traces.ListByRun(runID, query)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "TRACE_NOT_FOUND", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, map[string]any{"runId": runID, "traces": run.PageTraces(list, query)})
}

func (s *Server) handleSessionTraces(w http.ResponseWriter, r *http.Request) {
	sessionID := r.PathValue("sessionId")
	if sessionID == "" {
		writeError(w, http.StatusBadRequest, "invalid", "SESSION_INVALID", "sessionId required")
		return
	}
	query, err := traceQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "PAGINATION_INVALID", err.Error())
		return
	}
	list, err := s.App.Traces.ListBySession(sessionID, query)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "TRACE_NOT_FOUND", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, map[string]any{"sessionId": sessionID, "traces": run.PageTraces(list, query)})
}

func (s *Server) handleTrace(w http.ResponseWriter, r *http.Request) {
	t, err := s.App.Traces.Get(r.PathValue("traceId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "TRACE_NOT_FOUND", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, t)
}

func traceQuery(r *http.Request) (run.TraceQuery, error) {
	q := r.URL.Query()
	page := 1
	pageSize := 100
	var err error
	if v := q.Get("page"); v != "" {
		if page, err = strconv.Atoi(v); err != nil || page < 1 {
			return run.TraceQuery{}, errInvalidPagination("page")
		}
	}
	if v := q.Get("pageSize"); v != "" {
		if pageSize, err = strconv.Atoi(v); err != nil || pageSize < 1 || pageSize > 500 {
			return run.TraceQuery{}, errInvalidPagination("pageSize")
		}
	}
	return run.TraceQuery{Page: page, PageSize: pageSize}, nil
}

func errInvalidPagination(field string) error {
	return &paginationError{field: field}
}

type paginationError struct{ field string }

func (e *paginationError) Error() string { return "invalid " + e.field }
