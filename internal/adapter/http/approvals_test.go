package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"numen/internal/core/approval"
)

func TestApprovalEndpointRejectsNonApprover(t *testing.T) {
	ts, st := newChatTestServer(t)
	_ = st.Approvals.Create(approval.Request{
		ApprovalID: "a1", RunID: "r1", SessionID: "s1", RoleID: "assistant",
		CallID: "c1", UserID: "u1", RiskLevel: "HIGH",
		GateEnabled: true, Approvers: []string{"admin"}, Status: approval.StatusPending,
	})
	resp, err := http.Post(ts.URL+"/v1/approvals/a1/approve?by=alice&userId=alice&sessionId=alice&roleId=assistant", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-approver returned %d", resp.StatusCode)
	}
	resp, err = http.Post(ts.URL+"/v1/approvals/a1/approve?by=admin&userId=admin&sessionId=admin&roleId=assistant", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("approver returned %d", resp.StatusCode)
	}
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out["ok"] != true {
		t.Fatalf("approval failed: %+v", out)
	}
}

func TestApprovalListFiltersByIdentity(t *testing.T) {
	ts, st := newChatTestServer(t)
	_ = st.Approvals.Create(approval.Request{
		ApprovalID: "mine", RunID: "r1", SessionID: "s1", RoleID: "assistant",
		CallID: "c1", UserID: "u1", RiskLevel: "HIGH",
		GateEnabled: true, Approvers: []string{"admin"}, Status: approval.StatusPending,
	})
	_ = st.Approvals.Create(approval.Request{
		ApprovalID: "other", RunID: "r2", SessionID: "s1", RoleID: "assistant",
		CallID: "c2", UserID: "u2", RiskLevel: "HIGH",
		GateEnabled: true, Approvers: []string{"admin"}, Status: approval.StatusPending,
	})
	resp, err := http.Get(ts.URL + "/v1/approvals?userId=u1&sessionId=s1&roleId=assistant")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	items := out["data"].(map[string]any)["approvals"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["approvalId"] != "mine" {
		t.Fatalf("approval list not filtered by identity: %+v", out["data"])
	}
}
