package run_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"numen/internal/core/run"
)

func TestConcurrentRunsStayIsolated(t *testing.T) {
	svc, _ := newTestService(t)
	const n = 10
	ids := make([]run.ID, 0, n)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := svc.Start(context.Background(), run.SessionID(fmt.Sprintf("s%d", i)), "u1", 0, 0, nil)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			ids = append(ids, r.RunID)
			mu.Unlock()
		}()
	}
	wg.Wait()
	seen := map[run.ID]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Fatalf("duplicate id %s", id)
		}
		seen[id] = true
		waitStatus(t, svc, id, run.StatusSucceeded)
	}
}
