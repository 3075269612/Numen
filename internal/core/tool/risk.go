package tool

import "strings"

// RiskLevel drives governance decisions.
type RiskLevel string

const (
	RiskLow      RiskLevel = "low"
	RiskMedium   RiskLevel = "medium"
	RiskHigh     RiskLevel = "high"
	RiskCritical RiskLevel = "critical"
)

// RequiresApproval reports whether the call needs human approval.
func RequiresApproval(level RiskLevel) bool {
	return level == RiskHigh || level == RiskCritical
}

// DefaultDenied implements governance-by-default for high-risk calls.
func DefaultDenied(level RiskLevel) bool {
	return level == RiskHigh || level == RiskCritical
}

// NormalizeRisk maps unknown levels to high so unregistered tools are denied.
func NormalizeRisk(level RiskLevel) RiskLevel {
	switch RiskLevel(strings.ToLower(string(level))) {
	case RiskLow, RiskMedium, RiskHigh, RiskCritical:
		return RiskLevel(strings.ToLower(string(level)))
	default:
		return RiskHigh
	}
}

// IsKnownRisk reports whether the level is one of the four supported levels.
func IsKnownRisk(level RiskLevel) bool {
	switch RiskLevel(strings.ToLower(string(level))) {
	case RiskLow, RiskMedium, RiskHigh, RiskCritical:
		return true
	default:
		return false
	}
}
