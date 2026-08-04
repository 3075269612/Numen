package permission

import (
	"testing"

	"numen/internal/core/tool"
)

func TestDefaultDeniesHighRisk(t *testing.T) {
	p := NewThreshold(tool.RiskMedium, false)
	dec := p.Allowed(tool.Definition{RiskLevel: tool.RiskHigh})
	if dec.Allowed || !dec.Denied || dec.RequiresApproval {
		t.Fatalf("high risk should be denied by default: %+v", dec)
	}
}

func TestApprovalGateAllowsRequiresApproval(t *testing.T) {
	p := NewThreshold(tool.RiskMedium, true)
	dec := p.Allowed(tool.Definition{RiskLevel: tool.RiskHigh})
	if dec.Allowed || !dec.RequiresApproval {
		t.Fatalf("high risk should require approval when gate enabled: %+v", dec)
	}
}

func TestPerUserOverride(t *testing.T) {
	p := NewThreshold(tool.RiskMedium, false)
	p.PerUserRisk["admin"] = tool.RiskHigh
	dec := p.AllowedIn(tool.Definition{RiskLevel: tool.RiskHigh}, "admin", "", "")
	if !dec.Allowed {
		t.Fatalf("per-user override should allow high risk: %+v", dec)
	}
}
