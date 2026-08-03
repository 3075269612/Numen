package tool

// RiskLevel drives governance decisions.
type RiskLevel string

const (
	RiskLow    RiskLevel = "low"
	RiskMedium RiskLevel = "medium"
	RiskHigh   RiskLevel = "high"
)

// RequiresApproval reports whether the call needs human approval.
func RequiresApproval(level RiskLevel) bool { return level == RiskHigh }

// DefaultDenied implements governance-by-default for high-risk calls.
func DefaultDenied(level RiskLevel) bool { return level == RiskHigh }

// NormalizeRisk maps unknown levels to high so unregistered tools are denied.
func NormalizeRisk(level RiskLevel) RiskLevel {
	switch level {
	case RiskLow, RiskMedium, RiskHigh:
		return level
	default:
		return RiskHigh
	}
}
