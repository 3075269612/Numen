package eval

import "testing"

func TestValidateCaseSetValid(t *testing.T) {
	cs := CaseSet{
		SchemaVersion: "1.0",
		Cases: []GoldenCase{
			{ID: "c1", Category: "tool_call", UserMessage: "calc", ExpectedTool: "calculator"},
		},
	}
	if err := ValidateCaseSet(cs); err != nil {
		t.Fatalf("expected valid: %v", err)
	}
}

func TestValidateCaseSetDuplicateID(t *testing.T) {
	cs := CaseSet{
		SchemaVersion: "1.0",
		Cases: []GoldenCase{
			{ID: "c1", Category: "basic_chat", UserMessage: "hi"},
			{ID: "c1", Category: "basic_chat", UserMessage: "bye"},
		},
	}
	if err := ValidateCaseSet(cs); err == nil {
		t.Fatal("expected duplicate id error")
	}
}

func TestValidateCaseNoToolConflict(t *testing.T) {
	noTool := true
	c := GoldenCase{ID: "c1", Category: "edge_case", UserMessage: "no tool", ExpectNoTool: &noTool, ExpectedTool: "calculator"}
	if err := ValidateCase(c); err == nil {
		t.Fatal("expected conflict error")
	}
}

func TestLayerTagsDerivation(t *testing.T) {
	noTool := true
	c := GoldenCase{
		Category: "memory", UserMessage: "m", Setup: []string{"seed"}, ExpectReview: &noTool,
	}
	tags := c.LayerTags()
	for _, want := range []string{"Execution", "Context", "Lifecycle", "Observability", "Verification"} {
		if !containsString(tags, want) {
			t.Fatalf("missing layer %s in %v", want, tags)
		}
	}
}

func TestExpectedSequenceDefaultsToExpectedTool(t *testing.T) {
	c := GoldenCase{ExpectedTool: "calculator"}
	if got := c.ExpectedSequence(); len(got) != 1 || got[0] != "calculator" {
		t.Fatalf("unexpected sequence %v", got)
	}
}
