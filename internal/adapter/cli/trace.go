package cli

func (a *App) TraceGet(id string) {
	t, err := a.Traces.Get(id)
	if err != nil {
		Failure("not_found", "TRACE_NOT_FOUND", err.Error())
		return
	}
	Success(t)
}

func (a *App) RunTraces(runID string) {
	list, err := a.Traces.ListByRun(runID)
	if err != nil {
		Failure("not_found", "TRACE_NOT_FOUND", err.Error())
		return
	}
	Success(map[string]any{"runId": runID, "traces": list})
}
