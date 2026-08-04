package permission

import (
	"fmt"

	"numen/internal/core/tool"
)

// Decision is the structured outcome of a permission check.
type Decision struct {
	Allowed          bool           `json:"allowed"`
	RequiresApproval bool           `json:"requiresApproval,omitempty"`
	Denied           bool           `json:"denied,omitempty"`
	PolicyName       string         `json:"policyName,omitempty"`
	RiskLevel        tool.RiskLevel `json:"riskLevel,omitempty"`
	Reason           string         `json:"reason,omitempty"`
}

// Policy decides whether a tool call may execute in a context.
type Policy interface {
	Allowed(def tool.Definition) Decision
}

// ContextPolicy optionally supports per-user, per-session, and per-run overrides.
type ContextPolicy interface {
	AllowedIn(def tool.Definition, userID, sessionID, runID string) Decision
}

// DefaultRiskPolicy allows up to MaxRisk; HIGH/CRITICAL are denied by default
// and may only execute after an explicitly enabled approval gate approves them.
type DefaultRiskPolicy struct {
	MaxRisk        tool.RiskLevel
	ApprovalEnabled bool
	PerUserRisk    map[string]tool.RiskLevel
	PerSessionRisk map[string]tool.RiskLevel
	PerRunRisk     map[string]tool.RiskLevel
}

func NewDefault() Policy {
	return &DefaultRiskPolicy{MaxRisk: tool.RiskMedium}
}

// NewThreshold creates a policy with the given maximum risk and gate flag.
func NewThreshold(max tool.RiskLevel, approvalEnabled bool) *DefaultRiskPolicy {
	if !tool.IsKnownRisk(max) {
		max = tool.RiskMedium
	}
	return &DefaultRiskPolicy{
		MaxRisk:         max,
		ApprovalEnabled: approvalEnabled,
		PerUserRisk:     map[string]tool.RiskLevel{},
		PerSessionRisk:  map[string]tool.RiskLevel{},
		PerRunRisk:      map[string]tool.RiskLevel{},
	}
}

func (p *DefaultRiskPolicy) Allowed(def tool.Definition) Decision {
	return p.AllowedIn(def, "", "", "")
}

func (p *DefaultRiskPolicy) AllowedIn(def tool.Definition, userID, sessionID, runID string) Decision {
	max := p.MaxRisk
	if p.PerUserRisk != nil {
		if v, ok := p.PerUserRisk[userID]; ok {
			max = v
		}
	}
	if p.PerSessionRisk != nil {
		if v, ok := p.PerSessionRisk[sessionID]; ok {
			max = v
		}
	}
	if p.PerRunRisk != nil {
		if v, ok := p.PerRunRisk[runID]; ok {
			max = v
		}
	}
	if !tool.IsKnownRisk(max) {
		max = tool.RiskMedium
	}
	policyName := "default-risk-threshold"
	if max != tool.RiskMedium {
		policyName = "risk-threshold-" + string(max)
	}
	switch def.RiskLevel {
	case tool.RiskHigh, tool.RiskCritical:
		if RiskLevelOrdinal(def.RiskLevel) <= RiskLevelOrdinal(max) {
			return Decision{
				Allowed:    true,
				PolicyName: policyName,
				RiskLevel:  def.RiskLevel,
			}
		}
		if p.ApprovalEnabled {
			return Decision{
				Allowed:          false,
				RequiresApproval: true,
				PolicyName:       policyName,
				RiskLevel:        def.RiskLevel,
				Reason:           fmt.Sprintf("risk %s requires approval", def.RiskLevel),
			}
		}
		return Decision{
			Allowed:          false,
			Denied:           true,
			PolicyName:       policyName,
			RiskLevel:        def.RiskLevel,
			Reason:           fmt.Sprintf("risk %s exceeds max %s", def.RiskLevel, max),
		}
	default:
		return Decision{
			Allowed:    true,
			PolicyName: policyName,
			RiskLevel:  def.RiskLevel,
		}
	}
}

// RiskLevelOrdinal maps LOW..CRITICAL to 0..3 for threshold comparisons.
func RiskLevelOrdinal(level tool.RiskLevel) int {
	switch level {
	case tool.RiskLow:
		return 0
	case tool.RiskMedium:
		return 1
	case tool.RiskHigh:
		return 2
	case tool.RiskCritical:
		return 3
	default:
		return 2
	}
}
