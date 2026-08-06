package store_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"numen/internal/adapter/approval"
	"numen/internal/adapter/store/memory"
	"numen/internal/adapter/tool/dispatcher"
	filetool "numen/internal/adapter/tool/file"
	"numen/internal/core/permission"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
)

func TestTraceCompleteness(t *testing.T) {
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "notes", "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := memory.New()
	policy := sandbox.DefaultPolicy(base)
	reg := tool.NewRegistry()
	if err := reg.Register(&filetool.FileReadToolHandler{Policy: policy, Traces: m.Traces}); err != nil {
		t.Fatal(err)
	}
	if err := reg.RegisterAlias(&filetool.FileReadToolHandler{Policy: policy, Traces: m.Traces}, tool.Definition{
		Name:        "read_file",
		Description: "backward-compatible alias",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{"type": "string"},
			},
			"required": []any{"path"},
		},
		RiskLevel: tool.RiskLow,
	}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(&filetool.DocumentWriteToolHandler{Policy: policy, Traces: m.Traces}); err != nil {
		t.Fatal(err)
	}
	d := dispatcher.New(reg, m.Approvals, m.Traces)
	d.PollInterval = 5 * time.Millisecond
	d.Permissions = permission.NewThreshold(tool.RiskMedium, true)
	svc := run.NewService(m.Runs, m.Traces, m.Approvals, d)

	r, err := svc.Start(context.Background(), "s1", "u1", 0, 5*time.Second, []tool.Call{
		{ToolName: "file_read", Input: map[string]any{"path": "notes/a.txt"}},
		{ToolName: "document_write", Input: map[string]any{"path": "doc.md", "content": "# doc"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	var pendingID string
	for time.Now().Before(deadline) {
		list, _ := m.Approvals.List("pending")
		if len(list) > 0 {
			pendingID = list[0].ApprovalID
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if pendingID == "" {
		t.Fatal("pending approval not created")
	}
	if _, err := approval.Decide(m.Approvals, m.Traces, pendingID, "admin", "approved", time.Now); err != nil {
		t.Fatal(err)
	}

	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		cur, _ := svc.Status(r.RunID)
		if cur.Status == run.StatusSucceeded {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cur, _ := svc.Status(r.RunID)
	if cur.Status != run.StatusSucceeded {
		t.Fatalf("run did not succeed: %s", cur.Status)
	}

	traces, err := m.Traces.ListByRun(string(r.RunID))
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, tr := range traces {
		if tr.TraceID == "" {
			t.Fatal("trace without traceId")
		}
		counts[tr.Kind]++
	}
	finished := 0
	for _, tr := range traces {
		if tr.EventType == run.EventToolExecutionFinished {
			finished++
		}
	}
	if counts["lifecycle"] < 3 || finished != 2 || counts["permission"] < 2 || counts["approval"] < 2 {
		t.Fatalf("trace kinds incomplete: %+v", counts)
	}
}
