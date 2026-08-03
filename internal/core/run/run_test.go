package run_test

import (
	"context"
	"fmt"
	"testing"

	"numen/internal/core/run"
)

func TestRunIDUniqueness(t *testing.T) {
	svc, _ := newTestService(t)
	seen := map[run.ID]bool{}
	for i := 0; i < 100; i++ {
		r, err := svc.Start(context.Background(), run.SessionID(fmt.Sprintf("s%d", i)), "u1", 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		if seen[r.RunID] {
			t.Fatalf("duplicate runId %s", r.RunID)
		}
		seen[r.RunID] = true
	}
}

func TestTerminalStateRules(t *testing.T) {
	for _, s := range []run.Status{run.StatusSucceeded, run.StatusFailed, run.StatusCancelled, run.StatusTimedOut} {
		if !s.IsTerminal() {
			t.Fatalf("%s should be terminal", s)
		}
	}
	for _, s := range []run.Status{run.StatusPending, run.StatusRunning} {
		if s.IsTerminal() {
			t.Fatalf("%s should not be terminal", s)
		}
	}
}
