// Package fake provides deterministic test doubles for evaluation.
package fake

import (
	"context"

	"numen/internal/core/eval"
)

// Judge is a deterministic LLM-as-Judge double.
type Judge struct {
	ScoreValue  eval.JudgeScore
	EnabledFlag bool
	Err         error
	CallCount   int
}

// Enabled reports whether the fake judge is configured.
func (j *Judge) Enabled() bool {
	return j.EnabledFlag
}

// Score returns the fixed score.
func (j *Judge) Score(context.Context, eval.GoldenCase, eval.RunOutcome) (*eval.JudgeScore, error) {
	j.CallCount++
	if j.Err != nil {
		return nil, j.Err
	}
	out := j.ScoreValue
	return &out, nil
}
