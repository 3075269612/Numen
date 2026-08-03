package agent

// IterationBudget bounds one run's model and tool iterations independently.
type IterationBudget struct {
	MaxModelCalls int
	MaxToolCalls  int
}

// DefaultBudget matches the spec assumption of 30 model calls and 100 tool calls.
func DefaultBudget() IterationBudget {
	return IterationBudget{MaxModelCalls: 30, MaxToolCalls: 100}
}

// Normalize applies defaults and clamps invalid values to a positive floor.
func (b IterationBudget) Normalize() IterationBudget {
	if b.MaxModelCalls <= 0 {
		b.MaxModelCalls = DefaultBudget().MaxModelCalls
	}
	if b.MaxToolCalls <= 0 {
		b.MaxToolCalls = DefaultBudget().MaxToolCalls
	}
	return b
}
