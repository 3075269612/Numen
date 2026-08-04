package cli

import (
	"numen/internal/core/governance"
	"numen/internal/core/skill"
)

// SkillsIndex prints the prompt-facing skill index.
func (a *App) SkillsIndex() {
	if a.Skills == nil {
		Failure("tool_error", "SKILL_STORE_UNAVAILABLE", "skill store not configured")
		return
	}
	entries, err := a.Skills.Index()
	if err != nil {
		a.trace("skill", "skill_index_failed", map[string]any{"error": errText(err)})
		Failure("tool_error", "SKILL_INDEX_FAILED", errText(err))
		return
	}
	a.trace("skill", "skill_index", map[string]any{"count": len(entries)})
	Success(map[string]any{"skills": entries})
}

// SkillView prints one full skill document.
func (a *App) SkillView(skillID string) {
	if a.Skills == nil {
		Failure("tool_error", "SKILL_STORE_UNAVAILABLE", "skill store not configured")
		return
	}
	doc, err := a.Skills.Load(skillID)
	if err != nil {
		a.trace("skill", "skill_view_failed", map[string]any{"skillId": skillID, "error": errText(err)})
		Failure("not_found", "SKILL_NOT_FOUND", errText(err))
		return
	}
	a.trace("skill", "skill_view", map[string]any{"skillId": skillID})
	Success(doc)
}

// SkillEnable activates a skill using a real source trace.
func (a *App) SkillEnable(skillID, sourceTraceID, userID, sessionID, roleID string) {
	if a.Skills == nil {
		Failure("tool_error", "SKILL_STORE_UNAVAILABLE", "skill store not configured")
		return
	}
	id := governance.Identity{UserID: userID, SessionID: sessionID, RoleID: roleID}
	if err := id.Validate(); err != nil {
		Failure("denied", "IDENTITY_BOUNDARY", err.Error())
		return
	}
	doc, err := a.Skills.Load(skillID)
	if err != nil || doc.SourceTraceID != sourceTraceID {
		Failure("denied", "SKILL_SOURCE_MISMATCH", "source trace does not match skill draft")
		return
	}
	validator := &skill.SourceTraceValidator{Traces: a.Traces}
	if err := validator.ValidateSkillSource(sourceTraceID, id); err != nil {
		Failure("denied", "SKILL_SOURCE_INVALID", err.Error())
		return
	}
	if err := a.Skills.Enable(skillID, sourceTraceID); err != nil {
		a.trace("skill", "skill_enable_failed", map[string]any{"skillId": skillID, "error": errText(err)})
		Failure("tool_error", "SKILL_ENABLE_FAILED", errText(err))
		return
	}
	a.trace("skill", "skill_enabled", map[string]any{"skillId": skillID})
	Success(map[string]any{"enabled": skillID})
}
