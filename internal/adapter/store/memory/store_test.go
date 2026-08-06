package memory_test

import (
	"testing"
	"time"

	"numen/internal/adapter/store/memory"
	"numen/internal/core/approval"
	"numen/internal/core/run"
)

func TestRunCRUDAndContextConsistency(t *testing.T) {
	s := memory.NewRunStore()
	r := run.Run{RunID: "run_1", SessionID: "s1", UserID: "u1", Status: run.StatusPending, CreatedAt: time.Now()}
	if err := s.Create(r); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get("run_1")
	if err != nil {
		t.Fatal(err)
	}
	if got.SessionID != "s1" || got.UserID != "u1" || got.RunID != "run_1" {
		t.Fatalf("context mismatch: %+v", got)
	}
	got.Status = run.StatusRunning
	if err := s.Update(got); err != nil {
		t.Fatal(err)
	}
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].Status != run.StatusRunning {
		t.Fatalf("list failed: %v %+v", err, list)
	}
}

func TestTraceCRUD(t *testing.T) {
	s := memory.NewTraceStore()
	trace := run.Trace{TraceID: "t1", RunID: "r1", Kind: "tool", Action: "echo", Timestamp: time.Now()}
	if err := s.Append(trace); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get("t1")
	if err != nil || got.Action != "echo" {
		t.Fatalf("get failed: %v %+v", err, got)
	}
	list, err := s.ListByRun("r1")
	if err != nil || len(list) != 1 {
		t.Fatalf("list by run failed: %v %+v", err, list)
	}
}

func TestTraceSessionQueryAndPagination(t *testing.T) {
	s := memory.NewTraceStore()
	now := time.Now()
	for i := 0; i < 3; i++ {
		if err := s.Append(run.Trace{
			TraceID: "t" + string(rune('a'+i)), RunID: "r" + string(rune('1'+i/2)),
			SessionID: "s1", Step: -1, EventType: run.EventRunStarted,
			Timestamp: now.Add(time.Duration(i) * time.Millisecond),
		}); err != nil {
			t.Fatal(err)
		}
	}
	all, err := s.ListBySession("s1")
	if err != nil || len(all) != 3 {
		t.Fatalf("session query failed: %v %+v", err, all)
	}
	page, err := s.ListBySession("s1", run.TraceQuery{Page: 1, PageSize: 2})
	if err != nil || len(page) != 2 {
		t.Fatalf("session pagination failed: %v %+v", err, page)
	}
}

func TestTraceListAllAndPagination(t *testing.T) {
	s := memory.NewTraceStore()
	now := time.Now()
	for i := 0; i < 3; i++ {
		if err := s.Append(run.Trace{
			TraceID: "t" + string(rune('a'+i)), RunID: "r1",
			Step: -1, EventType: run.EventRunStarted,
			Timestamp: now.Add(time.Duration(i) * time.Millisecond),
		}); err != nil {
			t.Fatal(err)
		}
	}
	all, err := s.ListAll()
	if err != nil || len(all) != 3 {
		t.Fatalf("list all failed: %v %+v", err, all)
	}
	page, err := s.ListAll(run.TraceQuery{Page: 1, PageSize: 2})
	if err != nil || len(page) != 2 {
		t.Fatalf("list all pagination failed: %v %+v", err, page)
	}
}

func TestApprovalCRUD(t *testing.T) {
	s := memory.NewApprovalStore()
	a := approval.Request{ApprovalID: "a1", CallID: "c1", Status: approval.StatusPending}
	if err := s.Create(a); err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetByCallID("c1"); err != nil || got.ApprovalID != "a1" {
		t.Fatalf("get by call failed: %v %+v", err, got)
	}
	a.Status = approval.StatusApproved
	if err := s.Update(a); err != nil {
		t.Fatal(err)
	}
	list, err := s.List("approved")
	if err != nil || len(list) != 1 {
		t.Fatalf("list failed: %v %+v", err, list)
	}
}
