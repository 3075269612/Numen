package governance

import (
	"fmt"
	"time"

	"numen/internal/core/run"
)

// AuditGate makes audit-before-effect enforceable for sensitive operations.
type AuditGate struct {
	Traces run.TraceStore
	Now    func() time.Time
}

func (g *AuditGate) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

// Require appends an audit trace and fails the operation if the append fails.
func (g *AuditGate) Require(tr run.Trace) error {
	if g == nil || g.Traces == nil {
		return nil
	}
	if tr.TraceID == "" {
		tr.TraceID = run.NewTraceID()
	}
	if tr.Timestamp.IsZero() {
		tr.Timestamp = g.now()
	}
	if err := g.Traces.Append(tr); err != nil {
		return fmt.Errorf("audit write failed: %w", err)
	}
	return nil
}
