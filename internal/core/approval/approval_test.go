package approval_test

import (
	"context"
	"sync"
	"testing"
	"time"

	adapterapproval "numen/internal/adapter/approval"
	"numen/internal/adapter/store/memory"
	"numen/internal/adapter/tool/dispatcher"
	"numen/internal/core/approval"
	"numen/internal/core/tool"
)

type highTool struct{}

func (highTool) Name() string { return "high" }

func (highTool) Risk() tool.RiskLevel { return tool.RiskHigh }

func (highTool) Definition() tool.Definition {
	return tool.Definition{
		Name:        "high",
		Description: "high risk test tool",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		RiskLevel:   tool.RiskHigh,
	}
}

func (highTool) Run(context.Context, map[string]any) tool.Result {
	return tool.Success(map[string]any{"ok": true})
}

func newApprovalHarness(t *testing.T) (*dispatcher.Dispatcher, *memory.Stores) {
	t.Helper()
	m := memory.New()
	reg := tool.NewRegistry()
	if err := reg.Register(highTool{}); err != nil {
		t.Fatal(err)
	}
	d := dispatcher.New(reg, m.Approvals, m.Traces)
	d.PollInterval = 5 * time.Millisecond
	return d, m
}

func TestApprovedCallExecutes(t *testing.T) {
	d, m := newApprovalHarness(t)
	_ = m.Approvals.Create(approval.Request{
		ApprovalID: "a1", CallID: "call-a", RiskLevel: "high", Status: approval.StatusApproved,
	})
	resp := d.Dispatch(context.Background(), tool.Request{
		RunID: "r1", SessionID: "s1", UserID: "u1", ToolTimeout: time.Second,
		Calls: []tool.Call{{CallID: "call-a", ToolName: "high", RiskLevel: tool.RiskHigh}},
	})
	if len(resp.Calls) != 1 || resp.Calls[0].Result.Kind != "success" {
		t.Fatalf("approved call should execute: %+v", resp.Calls)
	}
}

func TestRejectedCallDenied(t *testing.T) {
	d, m := newApprovalHarness(t)
	_ = m.Approvals.Create(approval.Request{
		ApprovalID: "a2", CallID: "call-b", RiskLevel: "high", Status: approval.StatusRejected,
	})
	resp := d.Dispatch(context.Background(), tool.Request{
		RunID: "r1", SessionID: "s1", UserID: "u1", ToolTimeout: time.Second,
		Calls: []tool.Call{{CallID: "call-b", ToolName: "high", RiskLevel: tool.RiskHigh}},
	})
	r := resp.Calls[0].Result
	if r.ErrorKind != tool.KindDenied || r.Code != "APPROVAL_REJECTED" {
		t.Fatalf("rejected call should be denied: %+v", r)
	}
}

func TestPendingApprovalFlow(t *testing.T) {
	d, m := newApprovalHarness(t)
	var wg sync.WaitGroup
	wg.Add(1)
	var resp tool.Response
	go func() {
		defer wg.Done()
		resp = d.Dispatch(context.Background(), tool.Request{
			RunID: "r1", SessionID: "s1", UserID: "u1", ToolTimeout: 5 * time.Second,
			Calls: []tool.Call{{CallID: "call-p", ToolName: "high", RiskLevel: tool.RiskHigh}},
		})
	}()

	var pending approval.Request
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		list, _ := m.Approvals.List("pending")
		if len(list) > 0 {
			pending = list[0]
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if pending.ApprovalID == "" {
		t.Fatal("pending approval never created")
	}
	if _, err := adapterapproval.Decide(m.Approvals, m.Traces, pending.ApprovalID, "admin", approval.StatusApproved, time.Now); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if len(resp.Calls) != 1 || resp.Calls[0].Result.Kind != "success" {
		t.Fatalf("approved during wait should execute: %+v", resp.Calls)
	}
}
