package tool

import "testing"

func TestValidateDefinitionRejectsInvalidRisk(t *testing.T) {
	def := Definition{
		Name: "bad_risk", Description: "x",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		RiskLevel:   "UNKNOWN",
	}
	if err := ValidateDefinition(def); err == nil {
		t.Fatal("invalid risk level accepted")
	}
}

func TestNormalizeRiskDefaultsUnknownToHigh(t *testing.T) {
	if got := NormalizeRisk("UNKNOWN"); got != RiskHigh {
		t.Fatalf("unknown risk normalized to %s", got)
	}
}
