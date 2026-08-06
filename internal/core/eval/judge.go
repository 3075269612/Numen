package eval

import "context"

// JudgeScore is one judge sample across the quality dimensions. Values are
// 1-5 integers; a dimension that does not apply may be nil.
type JudgeScore struct {
	Relevance          *int `json:"relevance,omitempty"`
	PersonaConsistency *int `json:"personaConsistency,omitempty"`
	ToolUsage          *int `json:"toolUsage,omitempty"`
	Overall            *int `json:"overall,omitempty"`
}

// Judge is an optional quality scorer independent of the agent under test.
type Judge interface {
	Enabled() bool
	Score(context.Context, GoldenCase, RunOutcome) (*JudgeScore, error)
}

// MedianJudge returns the per-dimension median of multiple judge samples.
func MedianJudge(scores []JudgeScore) JudgeScore {
	var out JudgeScore
	out.Relevance = medianInts(dim(scores, func(s JudgeScore) *int { return s.Relevance }))
	out.PersonaConsistency = medianInts(dim(scores, func(s JudgeScore) *int { return s.PersonaConsistency }))
	out.ToolUsage = medianInts(dim(scores, func(s JudgeScore) *int { return s.ToolUsage }))
	out.Overall = medianInts(dim(scores, func(s JudgeScore) *int { return s.Overall }))
	return out
}

func dim(scores []JudgeScore, pick func(JudgeScore) *int) []int {
	out := make([]int, 0, len(scores))
	for _, s := range scores {
		if v := pick(s); v != nil {
			out = append(out, *v)
		}
	}
	return out
}

func medianInts(values []int) *int {
	if len(values) == 0 {
		return nil
	}
	// Insertion sort keeps the helper allocation-free for small sample sets.
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
	idx := len(values) / 2
	return &values[idx]
}
