package memory

import (
	"errors"
	"sort"
	"sync"

	"numen/internal/core/approval"
	"numen/internal/core/run"
)

var ErrNotFound = errors.New("record not found")

// RunStore is the in-memory run persistence.
type RunStore struct {
	mu   sync.RWMutex
	runs map[run.ID]run.Run
}

func NewRunStore() *RunStore {
	return &RunStore{runs: map[run.ID]run.Run{}}
}

func (s *RunStore) Create(r run.Run) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs[r.RunID] = r
	return nil
}

func (s *RunStore) Get(id run.ID) (run.Run, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.runs[id]
	if !ok {
		return run.Run{}, ErrNotFound
	}
	return r, nil
}

func (s *RunStore) List() ([]run.Run, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]run.Run, 0, len(s.runs))
	for _, r := range s.runs {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (s *RunStore) ListBySession(sessionID run.SessionID) ([]run.Run, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]run.Run, 0)
	for _, r := range s.runs {
		if r.SessionID == sessionID {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (s *RunStore) Update(r run.Run) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.runs[r.RunID]; !ok {
		return ErrNotFound
	}
	s.runs[r.RunID] = r
	return nil
}

func (s *RunStore) UpdateIfNotTerminal(r run.Run) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.runs[r.RunID]
	if !ok {
		return false, ErrNotFound
	}
	if cur.Status.IsTerminal() {
		return false, nil
	}
	s.runs[r.RunID] = r
	return true, nil
}

// TraceStore is the in-memory trace persistence.
type TraceStore struct {
	mu        sync.RWMutex
	traces    map[string]run.Trace
	byRun     map[string][]string
	bySession map[string][]string
}

func NewTraceStore() *TraceStore {
	return &TraceStore{
		traces:    map[string]run.Trace{},
		byRun:     map[string][]string{},
		bySession: map[string][]string{},
	}
}

func (s *TraceStore) Append(t run.Trace) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t.Step < 0 {
		t.Step = len(s.byRun[t.RunID])
	}
	s.traces[t.TraceID] = t
	s.byRun[t.RunID] = append(s.byRun[t.RunID], t.TraceID)
	s.bySession[t.SessionID] = append(s.bySession[t.SessionID], t.TraceID)
	return nil
}

func (s *TraceStore) ListAll(query ...run.TraceQuery) ([]run.Trace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]run.Trace, 0, len(s.traces))
	for _, t := range s.traces {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Timestamp.Equal(out[j].Timestamp) {
			return out[i].Timestamp.Before(out[j].Timestamp)
		}
		if out[i].Step != out[j].Step {
			return out[i].Step < out[j].Step
		}
		return out[i].TraceID < out[j].TraceID
	})
	if len(query) == 0 {
		return out, nil
	}
	return run.PageTraces(out, query[0]).Items, nil
}

func (s *TraceStore) ListByRun(runID string, query ...run.TraceQuery) ([]run.Trace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := s.byRun[runID]
	out := make([]run.Trace, 0, len(ids))
	for _, id := range ids {
		if t, ok := s.traces[id]; ok {
			out = append(out, t)
		}
	}
	if len(query) == 0 {
		return out, nil
	}
	return run.PageTraces(out, query[0]).Items, nil
}

func (s *TraceStore) ListBySession(sessionID string, query ...run.TraceQuery) ([]run.Trace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := s.bySession[sessionID]
	out := make([]run.Trace, 0, len(ids))
	for _, id := range ids {
		if t, ok := s.traces[id]; ok {
			out = append(out, t)
		}
	}
	if len(query) == 0 {
		return out, nil
	}
	return run.PageTraces(out, query[0]).Items, nil
}

func (s *TraceStore) Get(traceID string) (run.Trace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.traces[traceID]
	if !ok {
		return run.Trace{}, ErrNotFound
	}
	return t, nil
}

// ApprovalStore is the in-memory approval persistence.
type ApprovalStore struct {
	mu        sync.RWMutex
	approvals map[string]approval.Request
	byCall    map[string]string
}

func NewApprovalStore() *ApprovalStore {
	return &ApprovalStore{
		approvals: map[string]approval.Request{},
		byCall:    map[string]string{},
	}
}

func (s *ApprovalStore) Create(a approval.Request) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.approvals[a.ApprovalID] = a
	s.byCall[a.CallID] = a.ApprovalID
	return nil
}

func (s *ApprovalStore) Get(id string) (approval.Request, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.approvals[id]
	if !ok {
		return approval.Request{}, approval.ErrNotFound
	}
	return a, nil
}

func (s *ApprovalStore) GetByCallID(callID string) (approval.Request, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	aid, ok := s.byCall[callID]
	if !ok {
		return approval.Request{}, approval.ErrNotFound
	}
	a, ok := s.approvals[aid]
	if !ok {
		return approval.Request{}, approval.ErrNotFound
	}
	return a, nil
}

func (s *ApprovalStore) List(status string) ([]approval.Request, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]approval.Request, 0)
	for _, a := range s.approvals {
		if status == "" || string(a.Status) == status {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ApprovalID < out[j].ApprovalID })
	return out, nil
}

func (s *ApprovalStore) Update(a approval.Request) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.approvals[a.ApprovalID]; !ok {
		return approval.ErrNotFound
	}
	s.approvals[a.ApprovalID] = a
	s.byCall[a.CallID] = a.ApprovalID
	return nil
}

// Stores bundles the three persistence contracts for the memory mode.
type Stores struct {
	Runs       *RunStore
	Traces     *TraceStore
	Approvals  *ApprovalStore
	Executions *ExecutionStore
}

func New() *Stores {
	return &Stores{
		Runs:       NewRunStore(),
		Traces:     NewTraceStore(),
		Approvals:  NewApprovalStore(),
		Executions: NewExecutionStore(),
	}
}
