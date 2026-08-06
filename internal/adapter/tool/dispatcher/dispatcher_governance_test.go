package dispatcher

import (
	"context"
	"testing"
	"time"

	memstore "numen/internal/adapter/store/memory"
	"numen/internal/core/approval"
	"numen/internal/core/permission"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

type highRiskTool struct{}

func (highRiskTool) Name() string         { return "high_risk" }
func (highRiskTool) Risk() tool.RiskLevel { return tool.RiskHigh }
func (highRiskTool) Definition() tool.Definition {
	return tool.Definition{
		Name: "high_risk", Description: "high risk test tool",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		RiskLevel:   tool.RiskHigh, Source: tool.SourceBuiltin, EnabledByDefault: true,
	}
}
func (highRiskTool) Run(_ context.Context, _ map[string]any) tool.Result {
	return tool.Success(map[string]any{"ok": true})
}

func TestDefaultDenyHighRiskAndAudit(t *testing.T) {
	m := memstore.New()
	reg := tool.NewRegistry()
	if err := reg.Register(highRiskTool{}); err != nil {
		t.Fatal(err)
	}
	d := New(reg, m.Approvals, m.Traces)
	d.Executions = m.Executions
	d.Permissions = permission.NewThreshold(tool.RiskMedium, false)
	resp := d.Dispatch(context.Background(), tool.Request{
		RunID: "r1", SessionID: "s1", UserID: "u1", RoleID: "assistant",
		Calls: []tool.Call{{CallID: "c1", ToolName: "high_risk", Input: map[string]any{}}},
	})
	if len(resp.Calls) != 1 {
		t.Fatalf("call count %d", len(resp.Calls))
	}
	call := resp.Calls[0]
	if call.Result.Status != tool.ResultDenied {
		t.Fatalf("expected DENIED, got %s", call.Result.Status)
	}
	recs, _ := m.Executions.FindByRun("r1")
	if len(recs) != 1 || recs[0].Status != tool.ResultDenied {
		t.Fatalf("execution record missing denied status: %+v", recs)
	}
	traces, _ := m.Traces.ListByRun("r1")
	found := false
	for _, tr := range traces {
		if tr.EventType == run.EventPermissionDenied {
			found = true
		}
	}
	if !found {
		t.Fatal("PERMISSION_DENIED trace missing")
	}
}

func TestApprovalGateExecutesAfterApproval(t *testing.T) {
	m := memstore.New()
	reg := tool.NewRegistry()
	if err := reg.Register(highRiskTool{}); err != nil {
		t.Fatal(err)
	}
	d := New(reg, m.Approvals, m.Traces)
	d.Executions = m.Executions
	d.Permissions = permission.NewThreshold(tool.RiskMedium, true)
	d.Approvers = []string{"admin"}
	_ = m.Approvals.Create(approval.Request{
		ApprovalID: "a1", RunID: "r1", SessionID: "s1", RoleID: "assistant",
		CallID: "c1", UserID: "u1", RiskLevel: string(tool.RiskHigh),
		GateEnabled: true, Approvers: []string{"admin"}, Status: approval.StatusApproved,
	})
	done := make(chan tool.Response, 1)
	go func() {
		done <- d.Dispatch(context.Background(), tool.Request{
			RunID: "r1", SessionID: "s1", UserID: "u1", RoleID: "assistant",
			Calls: []tool.Call{{CallID: "c1", ToolName: "high_risk", Input: map[string]any{}}},
		})
	}()
	select {
	case resp := <-done:
		if resp.Calls[0].Result.Status != tool.ResultSuccess {
			t.Fatalf("approved call did not execute: %s", resp.Calls[0].Result.Status)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("dispatch timed out")
	}
}

func TestApprovalTimeoutMarksDenied(t *testing.T) {
	m := memstore.New()
	reg := tool.NewRegistry()
	if err := reg.Register(highRiskTool{}); err != nil {
		t.Fatal(err)
	}
	d := New(reg, m.Approvals, m.Traces)
	d.Executions = m.Executions
	d.Permissions = permission.NewThreshold(tool.RiskMedium, true)
	d.Approvers = []string{"admin"}
	d.ApprovalTimeout = 50 * time.Millisecond
	d.PollInterval = 5 * time.Millisecond
	done := make(chan tool.Response, 1)
	go func() {
		done <- d.Dispatch(context.Background(), tool.Request{
			RunID: "r-timeout", SessionID: "s1", UserID: "u1", RoleID: "assistant",
			Calls: []tool.Call{{CallID: "c-timeout", ToolName: "high_risk", Input: map[string]any{}}},
		})
	}()
	select {
	case resp := <-done:
		if resp.Calls[0].Result.Status != tool.ResultDenied {
			t.Fatalf("timeout should deny, got %s", resp.Calls[0].Result.Status)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("dispatch timed out")
	}
	req, err := m.Approvals.GetByCallID("c-timeout")
	if err != nil {
		t.Fatalf("approval not found: %v", err)
	}
	if req.Status != approval.StatusDenied {
		t.Fatalf("approval status %s, want denied", req.Status)
	}
}
