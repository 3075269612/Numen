package approval

import (
	"errors"
	"testing"
	"time"

	"numen/internal/core/approval"
	"numen/internal/core/run"
)

type memoryApprovalStore struct {
	byID map[string]approval.Request
}

func newStore() *memoryApprovalStore {
	return &memoryApprovalStore{byID: map[string]approval.Request{}}
}

func (s *memoryApprovalStore) Create(r approval.Request) error {
	s.byID[r.ApprovalID] = r
	return nil
}
func (s *memoryApprovalStore) Get(id string) (approval.Request, error) {
	r, ok := s.byID[id]
	if !ok {
		return approval.Request{}, errors.New("not found")
	}
	return r, nil
}
func (s *memoryApprovalStore) GetByCallID(callID string) (approval.Request, error) {
	for _, r := range s.byID {
		if r.CallID == callID {
			return r, nil
		}
	}
	return approval.Request{}, errors.New("not found")
}
func (s *memoryApprovalStore) List(status string) ([]approval.Request, error) {
	return nil, nil
}
func (s *memoryApprovalStore) Update(r approval.Request) error {
	s.byID[r.ApprovalID] = r
	return nil
}

type traceStore struct {
	items []run.Trace
}

func (s *traceStore) Append(t run.Trace) error                         { s.items = append(s.items, t); return nil }
func (s *traceStore) ListAll(q ...run.TraceQuery) ([]run.Trace, error) { return nil, nil }
func (s *traceStore) ListByRun(runID string, q ...run.TraceQuery) ([]run.Trace, error) {
	return nil, nil
}
func (s *traceStore) ListBySession(sessionID string, q ...run.TraceQuery) ([]run.Trace, error) {
	return nil, nil
}
func (s *traceStore) Get(traceID string) (run.Trace, error) { return run.Trace{}, nil }

func TestDecideRejectsNonApprover(t *testing.T) {
	s := newStore()
	req := approval.Request{
		ApprovalID: "a1", RunID: "r1", CallID: "c1", UserID: "alice",
		GateEnabled: true, Approvers: []string{"admin"}, Status: approval.StatusPending,
	}
	_ = s.Create(req)
	tr := &traceStore{}
	if _, err := Decide(s, tr, "a1", "alice", approval.StatusApproved, time.Now); err == nil {
		t.Fatal("non-approver accepted")
	}
	cur, _ := s.Get("a1")
	if cur.Status != approval.StatusPending {
		t.Fatalf("status changed to %s", cur.Status)
	}
}

func TestDecideApprovesConfiguredApprover(t *testing.T) {
	s := newStore()
	req := approval.Request{
		ApprovalID: "a2", RunID: "r1", CallID: "c1", UserID: "alice",
		GateEnabled: true, Approvers: []string{"admin"}, Status: approval.StatusPending,
	}
	_ = s.Create(req)
	tr := &traceStore{}
	got, err := Decide(s, tr, "a2", "admin", approval.StatusApproved, time.Now)
	if err != nil {
		t.Fatalf("approval failed: %v", err)
	}
	if got.Status != approval.StatusApproved {
		t.Fatalf("status %s", got.Status)
	}
	if len(tr.items) != 1 {
		t.Fatalf("audit trace count %d", len(tr.items))
	}
}
