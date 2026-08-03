package approval

import (
	"fmt"
	"time"

	"numen/internal/core/approval"
	"numen/internal/core/run"
)

// Decide resolves a pending approval and records the audit trace.
func Decide(s approval.Store, traces run.TraceStore, approvalID, by string, status approval.Status, now func() time.Time) (approval.Request, error) {
	if now == nil {
		now = time.Now
	}
	a, err := s.Get(approvalID)
	if err != nil {
		return a, err
	}
	if a.Status != approval.StatusPending {
		return a, fmt.Errorf("approval already decided")
	}
	a.Status = status
	a.DecidedBy = by
	a.DecidedAt = now()
	if err := s.Update(a); err != nil {
		return a, err
	}
	if traces != nil {
		action := "approval_rejected"
		if status == approval.StatusApproved {
			action = "approval_approved"
		}
		_ = traces.Append(run.Trace{
			TraceID:   run.NewTraceID(),
			RunID:     a.RunID,
			UserID:    a.UserID,
			Kind:      "approval",
			Action:    action,
			Detail:    map[string]any{"approvalId": a.ApprovalID, "decidedBy": by},
			Timestamp: now(),
		})
	}
	return a, nil
}
