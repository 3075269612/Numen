package governance

import (
	"encoding/json"
	"fmt"
	"time"

	"numen/internal/core/memory"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
)

// Duration marshals as a Go duration string in governance config JSON.
type Duration time.Duration

func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(d).String())
}

func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		var v time.Duration
		if err2 := json.Unmarshal(b, &v); err2 != nil {
			return err
		}
		*d = Duration(v)
		return nil
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return err
	}
	*d = Duration(v)
	return nil
}

// Std returns the standard library duration.
func (d Duration) Std() time.Duration { return time.Duration(d) }

// GovernanceConfig is the validated runtime governance policy.
type GovernanceConfig struct {
	MaxRisk              tool.RiskLevel                     `json:"maxRisk"`
	ApprovalEnabled      bool                               `json:"approvalEnabled"`
	ApprovalTimeout      Duration                           `json:"approvalTimeout"`
	Approvers            []string                           `json:"approvers"`
	OperatorUsers        []string                           `json:"operatorUsers"`
	PerUserRisk          map[string]tool.RiskLevel          `json:"perUserRisk,omitempty"`
	PerSessionRisk       map[string]tool.RiskLevel          `json:"perSessionRisk,omitempty"`
	PerRunRisk           map[string]tool.RiskLevel          `json:"perRunRisk,omitempty"`
	MemoryBans           map[string][]memory.MemoryCategory `json:"memoryBans,omitempty"`
	SkillTrustedSources  []string                           `json:"skillTrustedSources"`
	SkillSensitiveFields []string                           `json:"skillSensitiveFields,omitempty"`
	AutomationWhitelist  []Capability                       `json:"automationWhitelist"`
	Sandbox              sandbox.Policy                     `json:"sandbox"`
}

// DefaultConfig returns governance-by-default values for a workspace.
func DefaultConfig(baseDir string) GovernanceConfig {
	return GovernanceConfig{
		MaxRisk:             tool.RiskMedium,
		ApprovalEnabled:     false,
		ApprovalTimeout:     Duration(5 * time.Minute),
		Approvers:           []string{"admin"},
		OperatorUsers:       []string{"admin"},
		PerUserRisk:         map[string]tool.RiskLevel{},
		PerSessionRisk:      map[string]tool.RiskLevel{},
		PerRunRisk:          map[string]tool.RiskLevel{},
		MemoryBans:          map[string][]memory.MemoryCategory{},
		SkillTrustedSources: []string{"experience_applier"},
		SkillSensitiveFields: []string{
			"userId", "sessionId", "characterId", "email", "phone", "password", "token",
		},
		AutomationWhitelist: []Capability{CapMemoryWrite, CapSkillDraft},
		Sandbox:             sandbox.DefaultPolicy(baseDir),
	}
}

// Validate rejects invalid governance configuration before startup.
func (c GovernanceConfig) Validate() error {
	if !tool.IsKnownRisk(c.MaxRisk) {
		return fmt.Errorf("invalid maxRisk %q", c.MaxRisk)
	}
	if c.ApprovalEnabled && len(c.Approvers) == 0 {
		return fmt.Errorf("approvers required when approval is enabled")
	}
	for _, user := range c.OperatorUsers {
		if !ValidID(user) {
			return fmt.Errorf("invalid operator user %q", user)
		}
	}
	for _, level := range c.PerUserRisk {
		if !tool.IsKnownRisk(level) {
			return fmt.Errorf("invalid per-user risk %q", level)
		}
	}
	for _, level := range c.PerSessionRisk {
		if !tool.IsKnownRisk(level) {
			return fmt.Errorf("invalid per-session risk %q", level)
		}
	}
	for _, level := range c.PerRunRisk {
		if !tool.IsKnownRisk(level) {
			return fmt.Errorf("invalid per-run risk %q", level)
		}
	}
	for user, cats := range c.MemoryBans {
		if !ValidID(user) {
			return fmt.Errorf("invalid memory policy user %q", user)
		}
		for _, cat := range cats {
			if _, ok := memory.ParseMemoryCategory(string(cat)); !ok {
				return fmt.Errorf("invalid memory category %q", cat)
			}
		}
	}
	if len(c.AutomationWhitelist) == 0 {
		return fmt.Errorf("automation whitelist cannot be empty")
	}
	if err := c.Sandbox.Validate(); err != nil {
		return fmt.Errorf("sandbox policy invalid: %w", err)
	}
	return nil
}

// Normalize lowercases all risk levels so uppercase configs remain valid.
func (c *GovernanceConfig) Normalize() {
	c.MaxRisk = tool.NormalizeRisk(c.MaxRisk)
	for k, v := range c.PerUserRisk {
		c.PerUserRisk[k] = tool.NormalizeRisk(v)
	}
	for k, v := range c.PerSessionRisk {
		c.PerSessionRisk[k] = tool.NormalizeRisk(v)
	}
	for k, v := range c.PerRunRisk {
		c.PerRunRisk[k] = tool.NormalizeRisk(v)
	}
}
