package governance

import (
	"errors"
	"testing"

	"numen/internal/core/run"
)

type failTraceStore struct{}

func (failTraceStore) Append(run.Trace) error                         { return errors.New("disk full") }
func (failTraceStore) ListAll(...run.TraceQuery) ([]run.Trace, error) { return nil, nil }
func (failTraceStore) ListByRun(runID string, query ...run.TraceQuery) ([]run.Trace, error) {
	return nil, nil
}
func (failTraceStore) ListBySession(sessionID string, query ...run.TraceQuery) ([]run.Trace, error) {
	return nil, nil
}
func (failTraceStore) Get(traceID string) (run.Trace, error) { return run.Trace{}, nil }

func TestAuditGateFailsWhenTraceFails(t *testing.T) {
	g := &AuditGate{Traces: failTraceStore{}}
	if err := g.Require(run.Trace{Kind: "governance", Action: "test"}); err == nil {
		t.Fatal("audit failure did not block operation")
	}
}
