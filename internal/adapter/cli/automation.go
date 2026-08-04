package cli

import (
	"encoding/json"
	"fmt"
	"time"

	"numen/internal/core/governance"
	"numen/internal/core/memory"
	"numen/internal/core/run"
	"numen/internal/core/skill"
)

type automationMemoryWrite struct {
	Category string `json:"category"`
	Content  string `json:"content"`
}

type automationSkillWrite struct {
	SkillID     string `json:"skillId"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Body        string `json:"body"`
}

// AutomationApply submits whitelisted memory/skill writes through the trusted applier.
func (a *App) AutomationApply(sourceTrace, user, session, role, memoryWritesJSON, skillWritesJSON string) {
	if a.Applier == nil {
		Failure("invalid", "EXPERIENCE_APPLIER_UNAVAILABLE", "experience applier not configured")
		return
	}
	role = defaultRoleID(role)
	id := governance.Identity{UserID: user, SessionID: session, RoleID: role}
	if err := id.Validate(); err != nil {
		Failure("denied", "IDENTITY_BOUNDARY", err.Error())
		return
	}
	validator := &skill.SourceTraceValidator{Traces: a.Traces}
	if err := validator.Validate(sourceTrace, id); err != nil {
		Failure("denied", "AUTOMATION_SOURCE_INVALID", err.Error())
		return
	}
	review := skill.ExperienceReview{
		ReviewID:      "automation-" + run.NewTraceID(),
		RunID:         sourceTrace,
		SessionID:     session,
		UserID:        user,
		RoleID:        role,
		SourceTraceID: sourceTrace,
		Status:        skill.ReviewPending,
		CreatedAt:     time.Now(),
	}
	var memoryWrites []automationMemoryWrite
	if err := json.Unmarshal([]byte(memoryWritesJSON), &memoryWrites); err != nil {
		Failure("invalid", "BAD_MEMORY_WRITES", err.Error())
		return
	}
	for _, mw := range memoryWrites {
		cat, ok := memory.ParseMemoryCategory(mw.Category)
		if !ok {
			Failure("invalid", "INVALID_MEMORY_CATEGORY", fmt.Sprintf("invalid category %q", mw.Category))
			return
		}
		review.MemoryWrites = append(review.MemoryWrites, memory.MemoryWriteRequest{
			UserID: user, RoleID: role, Category: cat, Scope: memory.ScopeRole,
			Content: mw.Content, SourceSessionID: session, SourceTraceID: sourceTrace, Confidence: 80,
		})
	}
	var skillWrites []automationSkillWrite
	if err := json.Unmarshal([]byte(skillWritesJSON), &skillWrites); err != nil {
		Failure("invalid", "BAD_SKILL_WRITES", err.Error())
		return
	}
	for _, sw := range skillWrites {
		review.SkillWrites = append(review.SkillWrites, skill.SkillWritePlan{
			SkillID: sw.SkillID, Name: sw.Name, Description: sw.Description,
			Body: sw.Body, SourceTraceID: sourceTrace,
		})
	}
	res, err := a.Applier.Apply(review)
	if err != nil {
		Failure("denied", "AUTOMATION_CAPABILITY_DENIED", err.Error())
		return
	}
	Success(map[string]any{
		"status":          "succeeded",
		"memoriesWritten": res.MemoriesWritten,
		"skillsWritten":   res.SkillsWritten,
		"traceId":         sourceTrace,
	})
}

func defaultRoleID(role string) string {
	if role == "" {
		return "default"
	}
	return role
}
