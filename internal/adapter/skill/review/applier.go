package review

import (
	"fmt"
	"time"

	"numen/internal/core/governance"
	"numen/internal/core/memory"
	"numen/internal/core/run"
	"numen/internal/core/skill"
)

// Applier persists review memory writes and draft skills.
type Applier struct {
	Memories        memory.MemoryStore
	Skills          skill.SkillStore
	MemoryPolicy    memory.MemoryWritePolicy
	SkillPolicy     skill.SkillWritePolicy
	SourceValidator *skill.SourceTraceValidator
	Whitelist       *governance.Whitelist
	Traces          run.TraceStore
	Source          string
}

// New creates an applier.
func New(memories memory.MemoryStore, skills skill.SkillStore) *Applier {
	return &Applier{Memories: memories, Skills: skills}
}

// Apply persists all review writes.
func (a *Applier) Apply(review skill.ExperienceReview) (skill.ApplyResult, error) {
	var result skill.ApplyResult
	source := a.Source
	if source == "" {
		source = skill.TrustedExperienceApplier
	}
	id := governance.Identity{UserID: review.UserID, SessionID: review.SessionID, RoleID: review.RoleID}
	for _, w := range review.MemoryWrites {
		if w.SourceTraceID == "" {
			w.SourceTraceID = review.SourceTraceID
		}
		if w.SourceTraceID == "" {
			return result, fmt.Errorf("sourceTraceId required for memory write")
		}
		if a.Whitelist != nil && !a.Whitelist.Allowed(governance.CapMemoryWrite) {
			a.traceDenied(review, "memory.write", "capability not in whitelist")
			continue
		}
		if a.MemoryPolicy != nil && !a.MemoryPolicy.Allowed(w.UserID, w.Category) {
			a.traceDenied(review, "memory.write", "memory category denied by policy")
			continue
		}
		if err := a.traceApply(review, "memory_write_started", map[string]any{"category": string(w.Category)}); err != nil {
			a.traceDenied(review, "memory.write", "audit write failed before memory write")
			continue
		}
		if a.Memories != nil {
			if _, err := a.Memories.Write(w); err == nil {
				result.MemoriesWritten++
				_ = a.traceApply(review, "memory_write_applied", map[string]any{"category": string(w.Category)})
			} else {
				_ = a.traceApply(review, "memory_write_failed", map[string]any{"error": err.Error()})
			}
		}
	}
	for _, w := range review.SkillWrites {
		if w.SourceTraceID == "" {
			w.SourceTraceID = review.SourceTraceID
		}
		if w.SourceTraceID == "" {
			return result, fmt.Errorf("sourceTraceId required for skill write")
		}
		if a.Whitelist != nil && !a.Whitelist.Allowed(governance.CapSkillDraft) {
			a.traceDenied(review, "skill.draft", "capability not in whitelist")
			continue
		}
		if a.SkillPolicy != nil && !a.SkillPolicy.CanWrite(source) {
			a.traceDenied(review, "skill.draft", "untrusted source")
			continue
		}
		if a.SourceValidator != nil {
			if err := a.SourceValidator.Validate(w.SourceTraceID, id); err != nil {
				a.traceDenied(review, "skill.draft", err.Error())
				continue
			}
		}
		doc := skill.SkillDocument{
			SkillID:       w.SkillID,
			Name:          w.Name,
			Description:   w.Description,
			Body:          w.Body,
			Status:        skill.SkillDraft,
			SourceTraceID: "",
		}
		if a.SkillPolicy != nil {
			if err := a.SkillPolicy.ValidatePrivacy(doc); err != nil {
				a.traceDenied(review, "skill.draft", err.Error())
				continue
			}
		}
		appliedTraceID := run.NewTraceID()
		doc.SourceTraceID = appliedTraceID
		if err := a.traceApply(review, "skill_draft_started", map[string]any{"skillId": w.SkillID}); err != nil {
			a.traceDenied(review, "skill.draft", "audit write failed before skill write")
			continue
		}
		if a.Skills != nil {
			if err := a.Skills.CreateDraft(doc); err == nil {
				result.SkillsWritten++
				_ = a.traceApplyID(review, "skill_draft_applied", map[string]any{"skillId": w.SkillID}, appliedTraceID)
			} else {
				_ = a.traceApply(review, "skill_draft_failed", map[string]any{"skillId": w.SkillID, "error": err.Error()})
			}
		}
	}
	return result, nil
}

func (a *Applier) traceApply(review skill.ExperienceReview, action string, detail map[string]any) error {
	return a.traceApplyID(review, action, detail, run.NewTraceID())
}

func (a *Applier) traceApplyID(review skill.ExperienceReview, action string, detail map[string]any, traceID string) error {
	if a.Traces == nil {
		return nil
	}
	return a.Traces.Append(run.Trace{
		TraceID:   traceID,
		RunID:     review.RunID,
		SessionID: review.SessionID,
		UserID:    review.UserID,
		RoleID:    review.RoleID,
		Kind:      "experience",
		Action:    action,
		Detail:    detail,
		Timestamp: timeNow(),
	})
}

func (a *Applier) traceDenied(review skill.ExperienceReview, capability, reason string) {
	if a.Traces == nil {
		return
	}
	_ = a.Traces.Append(run.Trace{
		TraceID:   run.NewTraceID(),
		RunID:     review.RunID,
		SessionID: review.SessionID,
		UserID:    review.UserID,
		RoleID:    review.RoleID,
		EventType: run.EventAutomationWriteDenied,
		Kind:      "experience",
		Action:    "experience_write_denied",
		Detail:    map[string]any{"capability": capability, "reason": reason},
		Timestamp: timeNow(),
	})
}

func timeNow() time.Time { return time.Now() }
