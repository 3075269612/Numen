package eval

import (
	"encoding/json"
	"math"
	"sort"
)

// RateMetric is a ratio with its sample count. Value is nil when the metric
// did not participate.
type RateMetric struct {
	Value   *float64 `json:"value"`
	Samples int      `json:"samples"`
}

// LatencySummary aggregates a latency metric in milliseconds.
type LatencySummary struct {
	Avg     *float64 `json:"avg"`
	Median  *float64 `json:"median"`
	P95     *float64 `json:"p95"`
	Samples int      `json:"samples"`
}

// TokenSummary aggregates model token usage.
type TokenSummary struct {
	Total  int      `json:"total"`
	Avg    *float64 `json:"avg"`
	Median *float64 `json:"median"`
	P95    *float64 `json:"p95"`
}

// JudgeSummary reports the LLM-as-Judge quality score. Status is either
// "available" or "not_applicable".
type JudgeSummary struct {
	Status            string `json:"status"`
	Relevance         *int   `json:"relevance,omitempty"`
	PersonaConsistency *int   `json:"personaConsistency,omitempty"`
	ToolUsage         *int   `json:"toolUsage,omitempty"`
	Overall           *int   `json:"overall,omitempty"`
	Samples           int    `json:"samples"`
}

// McpSummary reports real MCP execution. This phase always reports
// not_applicable unless a real transport is configured in the future.
type McpSummary struct {
	Status  string   `json:"status"`
	Value   *float64 `json:"value,omitempty"`
	Samples int      `json:"samples"`
}

// MetricSet is the aggregate evaluation report summary.
type MetricSet struct {
	E2ESuccessRate             RateMetric     `json:"e2e_success_rate"`
	ToolSelectionAccuracy      RateMetric     `json:"tool_selection_accuracy"`
	ParameterAccuracy          RateMetric     `json:"parameter_accuracy"`
	NoToolAccuracy             RateMetric     `json:"no_tool_accuracy"`
	ToolLoopSuccessRate        RateMetric     `json:"tool_loop_success_rate"`
	ToolExecutionSuccessRate   RateMetric     `json:"tool_execution_success_rate"`
	FactAssertionPassRate      RateMetric     `json:"fact_assertion_pass_rate"`
	FirstTokenLatency          LatencySummary `json:"first_token_latency_ms"`
	TotalLatency               LatencySummary `json:"total_latency_ms"`
	TokenUsage                 TokenSummary   `json:"token_usage"`
	LLMJudgeQuality            JudgeSummary   `json:"llm_judge_quality"`
	ReviewTriggerAccuracy      RateMetric     `json:"review_trigger_accuracy"`
	MCPExecutionSuccessRate    McpSummary     `json:"mcp_execution_success_rate"`
}

// CaseScore is the per-case pass/fail result for every applicable metric.
type CaseScore struct {
	ToolSelectionApplicable bool
	ToolSelectionPass       bool
	ParameterApplicable     bool
	ParameterPass           bool
	NoToolApplicable        bool
	NoToolPass              bool
	ToolLoopApplicable      bool
	ToolLoopPass            bool
	AssertApplicable        bool
	AssertPass              bool
	ReviewApplicable        bool
	ReviewPass              bool
	E2EPass                 bool
}

// ScoreCase computes every applicable assertion for one case.
func ScoreCase(c GoldenCase, o RunOutcome) CaseScore {
	var s CaseScore
	if c.ExpectedTool != "" {
		s.ToolSelectionApplicable = true
		s.ToolSelectionPass = o.CalledTool(c.ExpectedTool)
	}
	if s.ToolSelectionPass && len(c.ExpectedParams) > 0 {
		s.ParameterApplicable = true
		s.ParameterPass = paramsMatch(o, c.ExpectedTool, c.ExpectedParams)
	}
	if c.ExpectsNoTool() {
		s.NoToolApplicable = true
		s.NoToolPass = !o.CalledAnyTool()
	}
	seq := c.ExpectedSequence()
	if len(seq) > 0 {
		s.ToolLoopApplicable = true
		s.ToolLoopPass = o.Ok() && orderedContains(o.ToolNames(), seq)
	}
	if len(c.AssertContains) > 0 {
		s.AssertApplicable = true
		s.AssertPass = true
		for _, want := range c.AssertContains {
			if !containsFold(o.FinalContent, want) {
				s.AssertPass = false
				break
			}
		}
	}
	if c.ExpectReview != nil {
		s.ReviewApplicable = true
		if o.Review == nil {
			s.ReviewPass = false
		} else {
			s.ReviewPass = o.Review.Triggered == *c.ExpectReview
		}
	}
	s.E2EPass = o.Ok() &&
		(!s.ToolSelectionApplicable || s.ToolSelectionPass) &&
		(!s.ParameterApplicable || s.ParameterPass) &&
		(!s.NoToolApplicable || s.NoToolPass) &&
		(!s.AssertApplicable || s.AssertPass) &&
		(!s.ReviewApplicable || s.ReviewPass)
	return s
}

// BuildMetricSet aggregates case scores and outcomes into the report summary.
func BuildMetricSet(cases []GoldenCase, outcomes []RunOutcome, scores []CaseScore, judgeSamples map[string][]JudgeScore, judgeEnabled bool) MetricSet {
	var ms MetricSet
	ms.MCPExecutionSuccessRate = McpSummary{Status: "not_applicable"}

	var toolSelHit, toolSelTotal, paramHit, paramTotal int
	var noToolHit, noToolTotal int
	var loopHit, loopTotal int
	var execHit, execTotal int
	var assertHit, assertTotal int
	var reviewHit, reviewTotal int
	var e2eHit int
	var ttfts []int64
	var totals []int64
	var tokens []int

	for i := range cases {
		o := outcomes[i]
		s := scores[i]
		if s.E2EPass {
			e2eHit++
		}
		if s.ToolSelectionApplicable {
			toolSelTotal++
			if s.ToolSelectionPass {
				toolSelHit++
			}
		}
		if s.ParameterApplicable {
			paramTotal++
			if s.ParameterPass {
				paramHit++
			}
		}
		if s.NoToolApplicable {
			noToolTotal++
			if s.NoToolPass {
				noToolHit++
			}
		}
		if s.ToolLoopApplicable {
			loopTotal++
			if s.ToolLoopPass {
				loopHit++
			}
		}
		for _, tc := range o.ToolCalls {
			execTotal++
			if tc.Status == "success" {
				execHit++
			}
		}
		if s.AssertApplicable {
			assertTotal++
			if s.AssertPass {
				assertHit++
			}
		}
		if s.ReviewApplicable {
			reviewTotal++
			if s.ReviewPass {
				reviewHit++
			}
		}
		if o.FirstTokenLatency != nil {
			ttfts = append(ttfts, *o.FirstTokenLatency)
		}
		if o.TotalLatencyMs > 0 {
			totals = append(totals, o.TotalLatencyMs)
		}
		tokens = append(tokens, o.InputTokens+o.OutputTokens)
	}

	ms.E2ESuccessRate = ratio(e2eHit, len(cases))
	ms.ToolSelectionAccuracy = ratio(toolSelHit, toolSelTotal)
	ms.ParameterAccuracy = ratio(paramHit, paramTotal)
	ms.NoToolAccuracy = ratio(noToolHit, noToolTotal)
	ms.ToolLoopSuccessRate = ratio(loopHit, loopTotal)
	ms.ToolExecutionSuccessRate = ratio(execHit, execTotal)
	ms.FactAssertionPassRate = ratio(assertHit, assertTotal)
	ms.ReviewTriggerAccuracy = ratio(reviewHit, reviewTotal)
	ms.FirstTokenLatency = latencySummary(ttfts)
	ms.TotalLatency = latencySummary(totals)
	ms.TokenUsage = tokenSummary(tokens)
	ms.LLMJudgeQuality = judgeSummary(judgeSamples, judgeEnabled)
	return ms
}

func ratio(hit, total int) RateMetric {
	if total == 0 {
		return RateMetric{Samples: 0}
	}
	v := round3(float64(hit) / float64(total))
	return RateMetric{Value: &v, Samples: total}
}

func paramsMatch(o RunOutcome, toolName string, expected map[string]any) bool {
	for _, tc := range o.ToolCalls {
		if tc.ToolName != toolName {
			continue
		}
		ok := true
		for key, want := range expected {
			got, exists := tc.Arguments[key]
			if !exists || !looseEqual(got, want) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func looseEqual(got, want any) bool {
	gs, gok := got.(string)
	ws, wok := want.(string)
	if gok && wok {
		return containsFold(gs, ws)
	}
	gb, _ := json.Marshal(got)
	wb, _ := json.Marshal(want)
	return string(gb) == string(wb)
}

func orderedContains(haystack, needles []string) bool {
	i := 0
	for _, item := range haystack {
		if i < len(needles) && item == needles[i] {
			i++
		}
	}
	return i == len(needles)
}

func containsFold(s, sub string) bool {
	if sub == "" {
		return true
	}
	// ASCII-only fold keeps deterministic behavior without Unicode tables.
	for i := 0; i+len(sub) <= len(s); i++ {
		if equalFoldASCII(s[i:i+len(sub)], sub) {
			return true
		}
	}
	return false
}

func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if foldASCII(a[i]) != foldASCII(b[i]) {
			return false
		}
	}
	return true
}

func foldASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

func latencySummary(values []int64) LatencySummary {
	if len(values) == 0 {
		return LatencySummary{}
	}
	nums := make([]float64, len(values))
	for i, v := range values {
		nums[i] = float64(v)
	}
	avg := round1(sum(nums) / float64(len(nums)))
	median := round1(quantile(nums, 0.5))
	p95 := round1(quantile(nums, 0.95))
	return LatencySummary{Avg: &avg, Median: &median, P95: &p95, Samples: len(values)}
}

func tokenSummary(values []int) TokenSummary {
	if len(values) == 0 {
		return TokenSummary{}
	}
	total := 0
	for _, v := range values {
		total += v
	}
	nums := make([]float64, len(values))
	for i, v := range values {
		nums[i] = float64(v)
	}
	avg := round1(float64(total) / float64(len(values)))
	median := round1(quantile(nums, 0.5))
	p95 := round1(quantile(nums, 0.95))
	return TokenSummary{Total: total, Avg: &avg, Median: &median, P95: &p95}
}

func judgeSummary(samples map[string][]JudgeScore, enabled bool) JudgeSummary {
	if !enabled || len(samples) == 0 {
		return JudgeSummary{Status: "not_applicable"}
	}
	var perCase []JudgeScore
	for _, shots := range samples {
		if len(shots) > 0 {
			perCase = append(perCase, MedianJudge(shots))
		}
	}
	out := JudgeSummary{Status: "available", Samples: len(perCase)}
	out.Relevance = medianOfDims(perCase, func(s JudgeScore) *int { return s.Relevance })
	out.PersonaConsistency = medianOfDims(perCase, func(s JudgeScore) *int { return s.PersonaConsistency })
	out.ToolUsage = medianOfDims(perCase, func(s JudgeScore) *int { return s.ToolUsage })
	out.Overall = medianOfDims(perCase, func(s JudgeScore) *int { return s.Overall })
	return out
}

func medianOfDims(scores []JudgeScore, pick func(JudgeScore) *int) *int {
	vals := make([]int, 0, len(scores))
	for _, s := range scores {
		if v := pick(s); v != nil {
			vals = append(vals, *v)
		}
	}
	return medianInts(vals)
}

func quantile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	cp := append([]float64(nil), sorted...)
	sort.Float64s(cp)
	idx := int(math.Ceil(q*float64(len(cp)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(cp) {
		idx = len(cp) - 1
	}
	return cp[idx]
}

func sum(values []float64) float64 {
	var out float64
	for _, v := range values {
		out += v
	}
	return out
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
