package tool_test

import (
	"testing"

	"numen/internal/core/tool"
)

func TestNormalizeRiskIncludesCritical(t *testing.T) {
	if tool.NormalizeRisk(tool.RiskCritical) != tool.RiskCritical {
		t.Fatal("critical should normalize to critical")
	}
	if !tool.IsKnownRisk(tool.RiskCritical) {
		t.Fatal("critical should be known")
	}
	if !tool.RequiresApproval(tool.RiskCritical) {
		t.Fatal("critical should require approval")
	}
	if !tool.DefaultDenied(tool.RiskCritical) {
		t.Fatal("critical should default denied")
	}
	if tool.IsKnownRisk("unknown") {
		t.Fatal("unknown risk should not be known")
	}
}
