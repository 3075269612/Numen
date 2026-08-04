package eval

import (
	"context"
	"testing"
)

type fakeDriver struct {
	outcomes map[string]RunOutcome
}

func (f *fakeDriver) Run(_ context.Context, c GoldenCase, _ RunConfig) (RunOutcome, error) {
	o := f.outcomes[c.ID]
	o.CaseID = c.ID
	o.SessionID = "eval-" + c.ID + "-main"
	return o, nil
}

func TestEvalRunnerProducesReport(t *testing.T) {
	cs := CaseSet{
		SchemaVersion: "1.0",
		Cases: []GoldenCase{
			{ID: "c1", Category: "basic_chat", UserMessage: "hi"},
			{ID: "c2", Category: "tool_call", UserMessage: "calc", ExpectedTool: "calculator"},
		},
	}
	driver := &fakeDriver{outcomes: map[string]RunOutcome{
		"c1": {Status: "succeeded"},
		"c2": {Status: "succeeded", ToolCalls: []ToolCallObservation{{ToolName: "calculator", Status: "success"}}},
	}}
	runner := &EvalRunner{Driver: driver}
	report, err := runner.Run(context.Background(), cs, RunConfig{Snapshot: Snapshot{Recorded: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Cases) != 2 {
		t.Fatalf("expected 2 case reports, got %d", len(report.Cases))
	}
	if report.Summary.ToolSelectionAccuracy.Value == nil || *report.Summary.ToolSelectionAccuracy.Value != 1 {
		t.Fatalf("expected tool selection 1, got %+v", report.Summary.ToolSelectionAccuracy)
	}
	if report.Execution.Mode != "sequential" {
		t.Fatalf("expected sequential, got %q", report.Execution.Mode)
	}
}
