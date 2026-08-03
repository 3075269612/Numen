package context

import (
	"time"

	"numen/internal/core/run"
)

// TraceEmitter appends a context-domain trace to the shared trace store.
type TraceEmitter func(kind, action string, detail map[string]any)

// NewTraceEmitter builds a trace emitter bound to one run context.
func NewTraceEmitter(traces run.TraceStore, runID, sessionID, userID string, now func() time.Time) TraceEmitter {
	if now == nil {
		now = time.Now
	}
	return func(kind, action string, detail map[string]any) {
		if traces == nil {
			return
		}
		_ = traces.Append(run.Trace{
			TraceID:   run.NewTraceID(),
			RunID:     runID,
			SessionID: sessionID,
			UserID:    userID,
			Kind:      kind,
			Action:    action,
			Detail:    detail,
			Timestamp: now(),
		})
	}
}
