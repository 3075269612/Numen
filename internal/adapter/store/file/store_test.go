package file_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"numen/internal/adapter/store/file"
	"numen/internal/core/approval"
	"numen/internal/core/run"
)

func TestPersistenceAcrossRestart(t *testing.T) {
	root := t.TempDir()
	st, err := file.New(root)
	if err != nil {
		t.Fatal(err)
	}
	r := run.Run{RunID: "run_1", SessionID: "s1", UserID: "u1", Status: run.StatusRunning, CreatedAt: time.Now()}
	if err := st.Runs.Create(r); err != nil {
		t.Fatal(err)
	}
	if err := st.Traces.Append(run.Trace{TraceID: "t1", RunID: "run_1", Kind: "lifecycle", Action: "run_started", Timestamp: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := st.Approvals.Create(approval.Request{ApprovalID: "a1", CallID: "c1", Status: approval.StatusPending}); err != nil {
		t.Fatal(err)
	}

	st2, err := file.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := st2.Runs.Get("run_1"); err != nil || got.SessionID != "s1" {
		t.Fatalf("run not recovered: %v %+v", err, got)
	}
	if _, err := st2.Traces.Get("t1"); err != nil {
		t.Fatalf("trace not recovered: %v", err)
	}
	if _, err := st2.Approvals.Get("a1"); err != nil {
		t.Fatalf("approval not recovered: %v", err)
	}
}

func TestNoTempFilesLeftBehind(t *testing.T) {
	root := t.TempDir()
	st, err := file.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Runs.Create(run.Run{RunID: "run_1", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "runs"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}

func TestJSONLinesAppendSemantics(t *testing.T) {
	root := t.TempDir()
	st, err := file.New(root)
	if err != nil {
		t.Fatal(err)
	}
	r := run.Run{RunID: "run_1", Status: run.StatusPending, CreatedAt: time.Now()}
	if err := st.Runs.Create(r); err != nil {
		t.Fatal(err)
	}
	r.Status = run.StatusRunning
	if err := st.Runs.Update(r); err != nil {
		t.Fatal(err)
	}
	got, err := st.Runs.Get("run_1")
	if err != nil || got.Status != run.StatusRunning {
		t.Fatalf("expected latest state: %v %+v", err, got)
	}
	data, err := os.ReadFile(filepath.Join(root, "runs", "run_1.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), "\n") != 2 {
		t.Fatalf("expected 2 JSON Lines, got %q", data)
	}
}

func TestTraceSessionQueryAndPagination(t *testing.T) {
	root := t.TempDir()
	st, err := file.New(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i := 0; i < 3; i++ {
		if err := st.Traces.Append(run.Trace{
			TraceID: "t" + string(rune('a'+i)), RunID: "r" + string(rune('1'+i/2)),
			SessionID: "s1", Step: -1, EventType: run.EventRunStarted,
			Timestamp: now.Add(time.Duration(i) * time.Millisecond),
		}); err != nil {
			t.Fatal(err)
		}
	}
	all, err := st.Traces.ListBySession("s1")
	if err != nil || len(all) != 3 {
		t.Fatalf("session query failed: %v %+v", err, all)
	}
	page, err := st.Traces.ListBySession("s1", run.TraceQuery{Page: 1, PageSize: 2})
	if err != nil || len(page) != 2 {
		t.Fatalf("session pagination failed: %v %+v", err, page)
	}
}

func TestTraceListAllAndPagination(t *testing.T) {
	root := t.TempDir()
	st, err := file.New(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i := 0; i < 3; i++ {
		if err := st.Traces.Append(run.Trace{
			TraceID: "t" + string(rune('a'+i)), RunID: "r1",
			Step: -1, EventType: run.EventRunStarted,
			Timestamp: now.Add(time.Duration(i) * time.Millisecond),
		}); err != nil {
			t.Fatal(err)
		}
	}
	all, err := st.Traces.ListAll()
	if err != nil || len(all) != 3 {
		t.Fatalf("list all failed: %v %+v", err, all)
	}
	page, err := st.Traces.ListAll(run.TraceQuery{Page: 1, PageSize: 2})
	if err != nil || len(page) != 2 {
		t.Fatalf("list all pagination failed: %v %+v", err, page)
	}
}
