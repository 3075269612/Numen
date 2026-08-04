package context

import (
	"time"

	"numen/internal/core/run"
)

// TraceEmitter appends a typed context-domain trace to the shared trace store.
type TraceEmitter func(eventType run.EventType, detail map[string]any) error

// NewTraceEmitter builds a trace emitter bound to one run context.
func NewTraceEmitter(traces run.TraceStore, runID, sessionID, userID string, now func() time.Time) TraceEmitter {
	if now == nil {
		now = time.Now
	}
	return func(eventType run.EventType, detail map[string]any) error {
		if traces == nil {
			return nil
		}
		return traces.Append(run.Trace{
			TraceID:   run.NewTraceID(),
			RunID:     runID,
			SessionID: sessionID,
			UserID:    userID,
			Step:      -1,
			EventType: eventType,
			Payload:   detail,
			Kind:      "context",
			Action:    string(eventType),
			Detail:    detail,
			Timestamp: now(),
		})
	}
}
