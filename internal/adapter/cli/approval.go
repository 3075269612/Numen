package cli

import (
	"time"

	adapterapproval "numen/internal/adapter/approval"
	"numen/internal/core/approval"
)

func (a *App) ApprovalList(status string) {
	list, err := a.Approvals.List(status)
	if err != nil {
		Failure("tool_error", "APPROVAL_LIST_FAILED", err.Error())
		return
	}
	Success(map[string]any{"approvals": list})
}

func (a *App) ApprovalDecide(id, by string, status approval.Status) {
	req, err := adapterapproval.Decide(a.Approvals, a.Traces, id, by, status, time.Now)
	if err != nil {
		Failure("conflict", "APPROVAL_DECIDE_FAILED", err.Error())
		return
	}
	Success(req)
}
