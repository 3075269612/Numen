package httpapi

import (
	"testing"

	"numen/internal/core/run"
)

func TestTraceSinkRegistryIsPerSink(t *testing.T) {
	s := &Server{traceSinks: map[string]func(run.Trace){}}
	first := make(chan run.Trace, 1)
	second := make(chan run.Trace, 1)
	removeFirst := s.addTraceSink(func(tr run.Trace) { first <- tr })
	s.addTraceSink(func(tr run.Trace) { second <- tr })

	s.dispatchTrace(run.Trace{RunID: "r1"})
	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("both sinks should receive trace: first=%d second=%d", len(first), len(second))
	}
	<-first
	<-second

	removeFirst()
	s.dispatchTrace(run.Trace{RunID: "r2"})
	if len(first) != 0 || len(second) != 1 {
		t.Fatalf("removed sink should not receive trace: first=%d second=%d", len(first), len(second))
	}
}
