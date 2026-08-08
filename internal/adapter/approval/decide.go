package approval

import (
	"errors"
	"fmt"
	"time"

	"numen/internal/core/approval"
	"numen/internal/core/run"
)

// ErrApproverNotAllowed is returned when a non-approver attempts to decide.
var ErrApproverNotAllowed = errors.New("approver not in configured list")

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
	if !a.CanDecide(by) {
		if traces != nil {
			_ = traces.Append(run.Trace{
				TraceID:   run.NewTraceID(),
				RunID:     a.RunID,
				SessionID: a.SessionID,
				UserID:    a.UserID,
				RoleID:    a.RoleID,
				Entry:     a.Entry,
				EventType: run.EventPermissionDenied,
				Kind:      "approval",
				Action:    "approver_not_allowed",
				Detail: map[string]any{
					"approvalId": a.ApprovalID,
					"decidedBy":  by,
					"reason":     "approver not in configured list",
				},
				Timestamp: now(),
			})
		}
		return a, fmt.Errorf("%w", ErrApproverNotAllowed)
	}
	a.Status = status
	a.DecidedBy = by
	a.DecidedAt = now()
	if traces != nil {
		action := "approval_rejected"
		if status == approval.StatusApproved {
			action = "approval_approved"
		}
		tr := run.Trace{
			TraceID:   run.NewTraceID(),
			RunID:     a.RunID,
			SessionID: a.SessionID,
			UserID:    a.UserID,
			RoleID:    a.RoleID,
			Entry:     a.Entry,
			EventType: run.EventApprovalDecided,
			Kind:      "approval",
			Action:    action,
			Detail:    map[string]any{"approvalId": a.ApprovalID, "decidedBy": by, "status": string(status)},
			Timestamp: now(),
		}
		if err := traces.Append(tr); err != nil {
			return a, fmt.Errorf("audit write failed before approval decision: %w", err)
		}
	}
	if err := s.Update(a); err != nil {
		return a, err
	}
	return a, nil
}
