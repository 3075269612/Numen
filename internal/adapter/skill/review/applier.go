package review

import (
	"fmt"

	"numen/internal/core/memory"
	"numen/internal/core/skill"
)

// Applier persists review memory writes and draft skills.
type Applier struct {
	Memories memory.MemoryStore
	Skills   skill.SkillStore
}

// New creates an applier.
func New(memories memory.MemoryStore, skills skill.SkillStore) *Applier {
	return &Applier{Memories: memories, Skills: skills}
}

// Apply persists all review writes.
func (a *Applier) Apply(review skill.ExperienceReview) (skill.ApplyResult, error) {
	var result skill.ApplyResult
	for _, w := range review.MemoryWrites {
		if w.SourceTraceID == "" {
			w.SourceTraceID = review.SourceTraceID
		}
		if w.SourceTraceID == "" {
			return result, fmt.Errorf("sourceTraceId required for memory write")
		}
		if a.Memories != nil {
			if _, err := a.Memories.Write(w); err == nil {
				result.MemoriesWritten++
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
		if a.Skills != nil {
			if err := a.Skills.CreateDraft(skill.SkillDocument{
				SkillID:       w.SkillID,
				Name:          w.Name,
				Description:   w.Description,
				Body:          w.Body,
				Status:        skill.SkillDraft,
				SourceTraceID: w.SourceTraceID,
			}); err == nil {
				result.SkillsWritten++
			}
		}
	}
	return result, nil
}
