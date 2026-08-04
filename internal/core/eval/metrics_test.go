package eval

import (
	"testing"
)

func TestScoreCaseToolSelectionAndParams(t *testing.T) {
	c := GoldenCase{
		ExpectedTool:   "calculator",
		ExpectedParams: map[string]any{"expression": "1+2"},
	}
	o := RunOutcome{
		Status: "succeeded",
		ToolCalls: []ToolCallObservation{
			{ToolName: "calculator", Arguments: map[string]any{"expression": "(1+2)"}},
		},
	}
	s := ScoreCase(c, o)
	if !s.ToolSelectionPass || !s.ParameterPass || !s.E2EPass {
		t.Fatalf("expected pass, got %+v", s)
	}
}

func TestScoreCaseNoToolAttemptFails(t *testing.T) {
	noTool := true
	c := GoldenCase{ExpectNoTool: &noTool}
	o := RunOutcome{
		Status: "succeeded",
		ToolCalls: []ToolCallObservation{
			{ToolName: "calculator", Status: "denied"},
		},
	}
	s := ScoreCase(c, o)
	if s.NoToolPass || s.E2EPass {
		t.Fatalf("expected no-tool failure, got %+v", s)
	}
}

func TestBuildMetricSetMCPNotApplicable(t *testing.T) {
	cases := []GoldenCase{{ID: "c1", Category: "basic_chat", UserMessage: "hi"}}
	o := RunOutcome{CaseID: "c1", Status: "succeeded"}
	scores := []CaseScore{ScoreCase(cases[0], o)}
	ms := BuildMetricSet(cases, []RunOutcome{o}, scores, nil, false)
	if ms.MCPExecutionSuccessRate.Status != "not_applicable" {
		t.Fatalf("expected mcp not_applicable, got %+v", ms.MCPExecutionSuccessRate)
	}
	if ms.E2ESuccessRate.Value == nil || *ms.E2ESuccessRate.Value != 1 {
		t.Fatalf("expected e2e 1, got %+v", ms.E2ESuccessRate)
	}
}

func TestBuildMetricSetToolLoopOrder(t *testing.T) {
	c := GoldenCase{ID: "c1", Category: "tool_call", UserMessage: "x", ExpectedToolSequence: []string{"a", "b"}}
	o := RunOutcome{Status: "succeeded", ToolCalls: []ToolCallObservation{{ToolName: "a"}, {ToolName: "c"}, {ToolName: "b"}}}
	s := ScoreCase(c, o)
	if !s.ToolLoopPass {
		t.Fatalf("expected ordered loop pass, got %+v", s)
	}
}
