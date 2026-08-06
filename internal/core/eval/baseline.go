package eval

import (
	"fmt"
	"math"
)

// BaselineTolerance controls regression classification.
type BaselineTolerance struct {
	Rates           float64 `json:"rates"`
	LatencyRelative float64 `json:"latencyRelative"`
	TokenRelative   float64 `json:"tokenRelative"`
}

// DefaultBaselineTolerance returns the project default tolerances.
func DefaultBaselineTolerance() BaselineTolerance {
	return BaselineTolerance{Rates: 0.05, LatencyRelative: 0.10, TokenRelative: 0.10}
}

// MetricDiff is one metric's delta between baseline and current report.
type MetricDiff struct {
	Key     string   `json:"key"`
	Base    *float64 `json:"base,omitempty"`
	Current *float64 `json:"current,omitempty"`
	Delta   *float64 `json:"delta,omitempty"`
	Status  string   `json:"status"`
}

// CaseDiff is one case's result delta.
type CaseDiff struct {
	CaseID    string `json:"caseId"`
	BaseOK    bool   `json:"baseOk"`
	CurrentOK bool   `json:"currentOk"`
	Changed   bool   `json:"changed"`
}

// BaselineDiff is the comparison result embedded in or produced from reports.
type BaselineDiff struct {
	Tolerance    BaselineTolerance `json:"tolerance"`
	Metrics      []MetricDiff      `json:"metrics"`
	Cases        []CaseDiff        `json:"cases"`
	AddedCases   []string          `json:"addedCases"`
	MissingCases []string          `json:"missingCases"`
}

// Diff compares two reports and classifies every comparable metric.
func Diff(base, current EvalReport, tol BaselineTolerance) (BaselineDiff, error) {
	if tol.Rates <= 0 {
		return BaselineDiff{}, fmt.Errorf("rates tolerance must be positive")
	}
	diff := BaselineDiff{Tolerance: tol}
	addRate := func(key string, b, c RateMetric, higherBetter bool) {
		if b.Value == nil || c.Value == nil {
			return
		}
		delta := round3(*c.Value - *b.Value)
		status := "unchanged"
		if higherBetter {
			switch {
			case delta > tol.Rates:
				status = "improvement"
			case delta < -tol.Rates:
				status = "regression"
			}
		} else {
			switch {
			case delta < -tol.Rates:
				status = "improvement"
			case delta > tol.Rates:
				status = "regression"
			}
		}
		diff.Metrics = append(diff.Metrics, MetricDiff{
			Key: key, Base: b.Value, Current: c.Value, Delta: &delta, Status: status,
		})
	}

	addRate("e2e_success_rate", base.Summary.E2ESuccessRate, current.Summary.E2ESuccessRate, true)
	addRate("tool_selection_accuracy", base.Summary.ToolSelectionAccuracy, current.Summary.ToolSelectionAccuracy, true)
	addRate("parameter_accuracy", base.Summary.ParameterAccuracy, current.Summary.ParameterAccuracy, true)
	addRate("no_tool_accuracy", base.Summary.NoToolAccuracy, current.Summary.NoToolAccuracy, true)
	addRate("tool_loop_success_rate", base.Summary.ToolLoopSuccessRate, current.Summary.ToolLoopSuccessRate, true)
	addRate("tool_execution_success_rate", base.Summary.ToolExecutionSuccessRate, current.Summary.ToolExecutionSuccessRate, true)
	addRate("fact_assertion_pass_rate", base.Summary.FactAssertionPassRate, current.Summary.FactAssertionPassRate, true)
	addRate("review_trigger_accuracy", base.Summary.ReviewTriggerAccuracy, current.Summary.ReviewTriggerAccuracy, true)
	addLatency := func(key string, b, c *float64, rel float64) {
		if b == nil || c == nil {
			return
		}
		delta := round3(*c - *b)
		threshold := math.Abs(*b * rel)
		status := "unchanged"
		switch {
		case delta < -threshold:
			status = "improvement"
		case delta > threshold:
			status = "regression"
		}
		diff.Metrics = append(diff.Metrics, MetricDiff{Key: key, Base: b, Current: c, Delta: &delta, Status: status})
	}
	addLatency("first_token_latency_ms_avg", base.Summary.FirstTokenLatency.Avg, current.Summary.FirstTokenLatency.Avg, tol.LatencyRelative)
	addLatency("total_latency_ms_avg", base.Summary.TotalLatency.Avg, current.Summary.TotalLatency.Avg, tol.LatencyRelative)
	addLatency("token_usage_avg", base.Summary.TokenUsage.Avg, current.Summary.TokenUsage.Avg, tol.TokenRelative)
	addLatency("token_usage_total", float64Ptr(float64(base.Summary.TokenUsage.Total)), float64Ptr(float64(current.Summary.TokenUsage.Total)), tol.TokenRelative)

	baseByID := map[string]bool{}
	for _, c := range base.Cases {
		baseByID[c.CaseID] = c.OK
	}
	currentByID := map[string]bool{}
	for _, c := range current.Cases {
		currentByID[c.CaseID] = c.OK
	}
	for id, bOK := range baseByID {
		cOK, ok := currentByID[id]
		if !ok {
			diff.MissingCases = append(diff.MissingCases, id)
			continue
		}
		diff.Cases = append(diff.Cases, CaseDiff{CaseID: id, BaseOK: bOK, CurrentOK: cOK, Changed: bOK != cOK})
		delete(currentByID, id)
	}
	for id := range currentByID {
		diff.AddedCases = append(diff.AddedCases, id)
	}
	return diff, nil
}

func float64Ptr(v float64) *float64 {
	return &v
}
