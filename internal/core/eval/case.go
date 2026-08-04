package eval

import (
	"errors"
	"fmt"
)

// GoldenCase is one black-box evaluation case. It describes only the input and
// the expected behavior, never the internal implementation.
type GoldenCase struct {
	ID                   string         `json:"id"`
	Category             string         `json:"category"`
	UserMessage          string         `json:"userMessage"`
	EnabledTools         []string       `json:"enabledTools,omitempty"`
	ExpectedTool         string         `json:"expectedTool,omitempty"`
	ExpectedParams       map[string]any `json:"expectedParams,omitempty"`
	ExpectNoTool         *bool          `json:"expectNoTool,omitempty"`
	AssertContains       []string       `json:"assertContains,omitempty"`
	ExpectReview         *bool          `json:"expectReview,omitempty"`
	Setup                []string       `json:"setup,omitempty"`
	MemorySetup          []string       `json:"memorySetup,omitempty"`
	ExpectedToolSequence []string       `json:"expectedToolSequence,omitempty"`
	Layers               []string       `json:"layers,omitempty"`
}

// CaseSet is the versioned container for one evaluation run.
type CaseSet struct {
	SchemaVersion string       `json:"schemaVersion"`
	Cases         []GoldenCase `json:"cases"`
}

var knownCategories = map[string]bool{
	"basic_chat":   true,
	"tool_call":    true,
	"edge_case":    true,
	"memory":       true,
	"self_improve": true,
	"mcp_bridge":   true,
}

var knownLayers = map[string]bool{
	"Execution":     true,
	"Tooling":       true,
	"Context":       true,
	"Lifecycle":     true,
	"Observability": true,
	"Verification":  true,
	"Governance":    true,
}

// ExpectsNoTool reports whether the case forbids any tool call.
func (c GoldenCase) ExpectsNoTool() bool {
	return c.ExpectNoTool != nil && *c.ExpectNoTool
}

// ExpectsReview reports whether review trigger expectation is configured.
func (c GoldenCase) ExpectsReview() bool {
	return c.ExpectReview != nil
}

// ExpectedSequence returns the ordered tool chain to score, defaulting to the
// single expected tool when no explicit sequence is configured.
func (c GoldenCase) ExpectedSequence() []string {
	if len(c.ExpectedToolSequence) > 0 {
		return c.ExpectedToolSequence
	}
	if c.ExpectedTool != "" {
		return []string{c.ExpectedTool}
	}
	return nil
}

// LayerTags returns the ETCLOVG layers served by this case. Explicit layers
// win; otherwise layers are derived from configured fields.
func (c GoldenCase) LayerTags() []string {
	if len(c.Layers) > 0 {
		out := make([]string, len(c.Layers))
		copy(out, c.Layers)
		return out
	}
	tags := []string{"Execution", "Observability", "Verification"}
	if c.ExpectedTool != "" || c.ExpectNoTool != nil || len(c.EnabledTools) > 0 {
		tags = append(tags, "Tooling")
	}
	if len(c.Setup) > 0 || len(c.MemorySetup) > 0 {
		tags = append(tags, "Context")
	}
	if c.ExpectReview != nil {
		tags = append(tags, "Lifecycle")
	}
	if c.Category == "mcp_bridge" {
		tags = append(tags, "Governance")
	}
	return uniqueStrings(tags)
}

// ValidateCaseSet validates the full case set before any evaluation starts.
func ValidateCaseSet(cs CaseSet) error {
	if cs.SchemaVersion == "" {
		return errors.New("schemaVersion required")
	}
	if len(cs.Cases) == 0 {
		return errors.New("at least one case required")
	}
	seen := map[string]bool{}
	for _, c := range cs.Cases {
		if c.ID == "" {
			return errors.New("case id required")
		}
		if seen[c.ID] {
			return fmt.Errorf("duplicate case id %q", c.ID)
		}
		seen[c.ID] = true
		if err := ValidateCase(c); err != nil {
			return fmt.Errorf("case %s: %w", c.ID, err)
		}
	}
	return nil
}

// ValidateCase validates a single golden case.
func ValidateCase(c GoldenCase) error {
	if c.ID == "" {
		return errors.New("id required")
	}
	if c.UserMessage == "" {
		return errors.New("userMessage required")
	}
	if !knownCategories[c.Category] {
		return fmt.Errorf("unknown category %q", c.Category)
	}
	if c.ExpectsNoTool() && (c.ExpectedTool != "" || len(c.ExpectedToolSequence) > 0) {
		return errors.New("expectNoTool conflicts with expected tool")
	}
	if c.ExpectedTool != "" && len(c.ExpectedToolSequence) > 0 && c.ExpectedToolSequence[0] != c.ExpectedTool {
		return errors.New("expectedToolSequence first item must match expectedTool")
	}
	for _, layer := range c.Layers {
		if !knownLayers[layer] {
			return fmt.Errorf("unknown layer %q", layer)
		}
	}
	return nil
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
