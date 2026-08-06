package review

import (
	"testing"

	corectx "numen/internal/core/context"
	"numen/internal/core/run"
	"numen/internal/core/skill"
)

func TestReviewConfigDefaultsAndValidation(t *testing.T) {
	cfg := DefaultReviewConfig()
	if cfg.MinToolCalls != 3 || cfg.MinModelCalls != 8 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.ExplicitConfidence <= cfg.InferredConfidence {
		t.Fatalf("explicit confidence must be higher: %+v", cfg)
	}
	bad := cfg
	bad.ExplicitConfidence = cfg.InferredConfidence
	if err := bad.Validate(); err == nil {
		t.Fatal("invalid confidence should be rejected")
	}
}

func TestReviewConfigDecideLowActivitySkips(t *testing.T) {
	cfg := DefaultReviewConfig()
	d := cfg.Decide(run.Run{ToolCallCount: 1, ModelCallCount: 2}, nil)
	if d.Trigger {
		t.Fatalf("low activity should skip: %+v", d)
	}
}

func TestReviewConfigDecideToolCallsTriggersInferred(t *testing.T) {
	cfg := DefaultReviewConfig()
	d := cfg.Decide(run.Run{ToolCallCount: 3, ModelCallCount: 1}, nil)
	if !d.Trigger || d.Kind != skill.ReviewTriggerInferred {
		t.Fatalf("tool calls should trigger inferred: %+v", d)
	}
}

func TestReviewConfigDecideModelCallsTriggersInferred(t *testing.T) {
	cfg := DefaultReviewConfig()
	d := cfg.Decide(run.Run{ToolCallCount: 0, ModelCallCount: 8}, nil)
	if !d.Trigger || d.Kind != skill.ReviewTriggerInferred {
		t.Fatalf("model calls should trigger inferred: %+v", d)
	}
}

func TestReviewConfigDecideExplicitSignalTriggersExplicit(t *testing.T) {
	cfg := DefaultReviewConfig()
	messages := []corectx.Message{{
		Role:    corectx.RoleUser,
		Content: "请记住我以后回复要简洁",
	}}
	d := cfg.Decide(run.Run{}, messages)
	if !d.Trigger || d.Kind != skill.ReviewTriggerExplicit {
		t.Fatalf("explicit signal should trigger: %+v", d)
	}
}
