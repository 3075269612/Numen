package permission

import (
	"fmt"

	"numen/internal/core/tool"
)

// Decision is the structured outcome of a permission check.
type Decision struct {
	Allowed          bool           `json:"allowed"`
	RequiresApproval bool           `json:"requiresApproval,omitempty"`
	PolicyName       string         `json:"policyName,omitempty"`
	RiskLevel        tool.RiskLevel `json:"riskLevel,omitempty"`
	Reason           string         `json:"reason,omitempty"`
}

// Policy decides whether a tool call may execute in a context.
type Policy interface {
	Allowed(def tool.Definition) Decision
}

// DefaultRiskPolicy allows up to MEDIUM; HIGH/CRITICAL require approval.
type DefaultRiskPolicy struct {
	MaxRisk tool.RiskLevel
}

func NewDefault() Policy {
	return &DefaultRiskPolicy{MaxRisk: tool.RiskMedium}
}

func (p *DefaultRiskPolicy) Allowed(def tool.Definition) Decision {
	switch def.RiskLevel {
	case tool.RiskHigh, tool.RiskCritical:
		return Decision{
			Allowed:          false,
			RequiresApproval: true,
			PolicyName:       "default-risk-threshold",
			RiskLevel:        def.RiskLevel,
			Reason:           fmt.Sprintf("risk %s requires approval", def.RiskLevel),
		}
	default:
		return Decision{
			Allowed:    true,
			PolicyName: "default-risk-threshold",
			RiskLevel:  def.RiskLevel,
		}
	}
}
