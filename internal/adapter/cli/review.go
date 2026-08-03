package cli

// ReviewsList prints background reviews for a run.
func (a *App) ReviewsList(runID string) {
	if a.Reviews == nil {
		Failure("tool_error", "REVIEW_STORE_UNAVAILABLE", "review store not configured")
		return
	}
	reviews, err := a.Reviews.ListByRun(runID)
	if err != nil {
		a.trace("review", "review_list_failed", map[string]any{"runId": runID, "error": errText(err)})
		Failure("tool_error", "REVIEW_LIST_FAILED", errText(err))
		return
	}
	a.trace("review", "review_list", map[string]any{"runId": runID, "count": len(reviews)})
	Success(map[string]any{"reviews": reviews})
}
