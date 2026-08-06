package skill

import (
	"fmt"
	"strings"

	"numen/internal/core/governance"
	"numen/internal/core/run"
)

const TrustedExperienceApplier = "experience_applier"

// SkillWritePolicy controls which channel may create or update skills.
type SkillWritePolicy interface {
	CanWrite(source string) bool
	ValidatePrivacy(doc SkillDocument) error
}

// DefaultSkillWritePolicy allows only trusted channels and rejects sensitive fields.
type DefaultSkillWritePolicy struct {
	TrustedSources  []string
	SensitiveFields []string
}

// NewDefaultSkillWritePolicy returns the ExperienceApplier-only default.
func NewDefaultSkillWritePolicy() *DefaultSkillWritePolicy {
	return &DefaultSkillWritePolicy{
		TrustedSources:  []string{TrustedExperienceApplier},
		SensitiveFields: []string{"userId", "sessionId", "characterId", "email", "phone", "password", "token"},
	}
}

func (p *DefaultSkillWritePolicy) CanWrite(source string) bool {
	for _, s := range p.TrustedSources {
		if s == source {
			return true
		}
	}
	return false
}

func (p *DefaultSkillWritePolicy) ValidatePrivacy(doc SkillDocument) error {
	lower := strings.ToLower(doc.Name + "\n" + doc.Description + "\n" + doc.Body)
	for _, f := range p.SensitiveFields {
		needle := strings.ToLower(f)
		if strings.Contains(lower, needle) {
			return fmt.Errorf("skill content contains sensitive field %q", f)
		}
	}
	return nil
}

// SourceTraceValidator verifies that a skill write originates from a real run.
type SourceTraceValidator struct {
	Traces run.TraceStore
}

func (v *SourceTraceValidator) Validate(traceID string, id governance.Identity) error {
	if v == nil || v.Traces == nil {
		return fmt.Errorf("source trace validation unavailable")
	}
	tr, err := v.Traces.Get(traceID)
	if err != nil {
		return fmt.Errorf("source trace not found")
	}
	if tr.UserID != id.UserID || tr.SessionID != id.SessionID || tr.RoleID != id.RoleID {
		return fmt.Errorf("source trace identity does not match request")
	}
	return nil
}

// ValidateSkillSource verifies that a trace was produced by the trusted
// ExperienceApplier skill path, not by an arbitrary run.
func (v *SourceTraceValidator) ValidateSkillSource(traceID string, id governance.Identity) error {
	if err := v.Validate(traceID, id); err != nil {
		return err
	}
	tr, err := v.Traces.Get(traceID)
	if err != nil {
		return fmt.Errorf("source trace not found")
	}
	if tr.Kind != "experience" || !strings.Contains(strings.ToLower(tr.Action), "skill") {
		return fmt.Errorf("source trace is not an ExperienceApplier skill trace")
	}
	return nil
}

// ValidateSkillSourceForSkill verifies a source trace belongs to a skill's
// recorded source history in addition to being a valid ExperienceApplier trace.
func (v *SourceTraceValidator) ValidateSkillSourceForSkill(traceID string, id governance.Identity, history []string) error {
	if err := v.ValidateSkillSource(traceID, id); err != nil {
		return err
	}
	for _, h := range history {
		if h == traceID {
			return nil
		}
	}
	return fmt.Errorf("source trace does not belong to skill source history")
}
