package eval

import "testing"

func TestBuildLayerMatrix(t *testing.T) {
	cases := []GoldenCase{
		{ID: "c1", Category: "tool_call", UserMessage: "x", ExpectedTool: "calculator"},
		{ID: "c2", Category: "basic_chat", UserMessage: "hi"},
	}
	reports := []CaseReport{
		{CaseID: "c1", OK: true, Layers: cases[0].LayerTags()},
		{CaseID: "c2", OK: false, Layers: cases[1].LayerTags()},
	}
	matrix := BuildLayerMatrix(cases, reports)
	for _, layer := range matrix.Layers {
		if layer.Layer == "Tooling" && layer.CoveredCases != 1 {
			t.Fatalf("expected one tooling case, got %+v", layer)
		}
		if layer.Layer == "Execution" && layer.CoveredCases != 2 {
			t.Fatalf("expected two execution cases, got %+v", layer)
		}
	}
}

func TestNewCaseReportReviewTrigger(t *testing.T) {
	expect := true
	c := GoldenCase{ID: "c1", Category: "self_improve", UserMessage: "remember", ExpectReview: &expect}
	o := RunOutcome{CaseID: "c1", Status: "succeeded", Review: &ReviewObservation{Triggered: true}}
	s := ScoreCase(c, o)
	rep := NewCaseReport(c, o, s, nil)
	if rep.ReviewTriggerPass == nil || !*rep.ReviewTriggerPass || !rep.OK {
		t.Fatalf("expected review pass, got %+v", rep)
	}
}
