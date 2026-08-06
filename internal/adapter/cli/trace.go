package cli

import "numen/internal/core/run"

func (a *App) TraceGet(id string) {
	t, err := a.Traces.Get(id)
	if err != nil {
		Failure("not_found", "TRACE_NOT_FOUND", err.Error())
		return
	}
	Success(t)
}

func (a *App) RunTraces(runID string, page, pageSize int) {
	query := run.TraceQuery{Page: page, PageSize: pageSize}
	list, err := a.Traces.ListByRun(runID, query)
	if err != nil {
		Failure("not_found", "TRACE_NOT_FOUND", err.Error())
		return
	}
	Success(map[string]any{"runId": runID, "traces": run.PageTraces(list, query)})
}

func (a *App) AllTraces(page, pageSize int) {
	query := run.TraceQuery{Page: page, PageSize: pageSize}
	list, err := a.Traces.ListAll(query)
	if err != nil {
		Failure("not_found", "TRACE_NOT_FOUND", err.Error())
		return
	}
	Success(map[string]any{"traces": run.PageTraces(list, query)})
}

func (a *App) SessionTraces(sessionID string, page, pageSize int) {
	query := run.TraceQuery{Page: page, PageSize: pageSize}
	list, err := a.Traces.ListBySession(sessionID, query)
	if err != nil {
		Failure("not_found", "TRACE_NOT_FOUND", err.Error())
		return
	}
	Success(map[string]any{"sessionId": sessionID, "traces": run.PageTraces(list, query)})
}
