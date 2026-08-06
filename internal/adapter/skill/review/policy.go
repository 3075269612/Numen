package review

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	corectx "numen/internal/core/context"
	"numen/internal/core/run"
	"numen/internal/core/skill"
)

// ReviewConfig controls when a background review triggers and how confident
// explicit versus inferred reviews are.
type ReviewConfig struct {
	Enabled                bool     `json:"enabled"`
	MinToolCalls           int      `json:"minToolCalls"`
	MinModelCalls          int      `json:"minModelCalls"`
	ExplicitConfidence     int      `json:"explicitConfidence"`
	InferredConfidence     int      `json:"inferredConfidence"`
	ExplicitSignalKeywords []string `json:"explicitSignalKeywords"`
}

// DefaultReviewConfig returns the conservative configurable defaults.
func DefaultReviewConfig() ReviewConfig {
	return ReviewConfig{
		Enabled:            true,
		MinToolCalls:       3,
		MinModelCalls:      8,
		ExplicitConfidence: 90,
		InferredConfidence: 80,
		ExplicitSignalKeywords: []string{
			"记住", "记得", "以后", "总是", "每次", "流程", "工作流",
			"改变", "优化", "技能", "remember", "always", "workflow",
			"change", "skill",
		},
	}
}

// Normalize fills missing fields with defaults.
func (c *ReviewConfig) Normalize() {
	def := DefaultReviewConfig()
	if c.MinToolCalls <= 0 {
		c.MinToolCalls = def.MinToolCalls
	}
	if c.MinModelCalls <= 0 {
		c.MinModelCalls = def.MinModelCalls
	}
	if c.ExplicitConfidence <= 0 {
		c.ExplicitConfidence = def.ExplicitConfidence
	}
	if c.InferredConfidence <= 0 {
		c.InferredConfidence = def.InferredConfidence
	}
	if len(c.ExplicitSignalKeywords) == 0 {
		c.ExplicitSignalKeywords = append([]string(nil), def.ExplicitSignalKeywords...)
	}
}

// Validate rejects invalid confidence and threshold values.
func (c ReviewConfig) Validate() error {
	if c.MinToolCalls < 0 || c.MinModelCalls < 0 {
		return fmt.Errorf("review thresholds must be non-negative")
	}
	if c.ExplicitConfidence < 0 || c.ExplicitConfidence > 100 || c.InferredConfidence < 0 || c.InferredConfidence > 100 {
		return fmt.Errorf("review confidence must be within 0..100")
	}
	if c.ExplicitConfidence <= c.InferredConfidence {
		return fmt.Errorf("explicit confidence must be strictly higher than inferred confidence")
	}
	return nil
}

// LoadReviewConfig reads and normalizes a review config file.
func LoadReviewConfig(path string) (ReviewConfig, error) {
	cfg := DefaultReviewConfig()
	if path == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ReviewConfig{}, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return ReviewConfig{}, err
	}
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return ReviewConfig{}, err
	}
	return cfg, nil
}

// TriggerDecision is the result of evaluating one run against the review policy.
type TriggerDecision struct {
	Trigger bool
	Kind    skill.ReviewTriggerKind
	Reason  string
}

// Decide returns whether a run should trigger a background review.
func (c ReviewConfig) Decide(r run.Run, messages []corectx.Message) TriggerDecision {
	if !c.Enabled {
		return TriggerDecision{}
	}
	if kind, reason := matchExplicitSignal(messages, c.ExplicitSignalKeywords); kind {
		return TriggerDecision{Trigger: true, Kind: skill.ReviewTriggerExplicit, Reason: reason}
	}
	if r.ToolCallCount >= c.MinToolCalls {
		return TriggerDecision{
			Trigger: true,
			Kind:    skill.ReviewTriggerInferred,
			Reason:  fmt.Sprintf("tool_calls=%d", r.ToolCallCount),
		}
	}
	if r.ModelCallCount >= c.MinModelCalls {
		return TriggerDecision{
			Trigger: true,
			Kind:    skill.ReviewTriggerInferred,
			Reason:  fmt.Sprintf("model_calls=%d", r.ModelCallCount),
		}
	}
	return TriggerDecision{}
}

func matchExplicitSignal(messages []corectx.Message, keywords []string) (bool, string) {
	for _, m := range messages {
		if m.Role != corectx.RoleUser {
			continue
		}
		lower := strings.ToLower(m.Content)
		for _, kw := range keywords {
			if strings.Contains(lower, strings.ToLower(kw)) {
				return true, "signal=" + kw
			}
		}
	}
	return false, ""
}
