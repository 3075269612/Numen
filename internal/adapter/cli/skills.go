package cli

import (
	"time"

	"numen/internal/core/run"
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

// SkillEnable activates a draft or disabled skill.
func (a *App) SkillEnable(skillID string) {
	if a.Skills == nil {
		Failure("tool_error", "SKILL_STORE_UNAVAILABLE", "skill store not configured")
		return
	}
	traceID := run.NewTraceID()
	if a.Traces != nil {
		_ = a.Traces.Append(run.Trace{TraceID: traceID, Kind: "skill", Action: "skill_enable", Timestamp: time.Now()})
	}
	if err := a.Skills.Enable(skillID, traceID); err != nil {
		a.trace("skill", "skill_enable_failed", map[string]any{"skillId": skillID, "error": errText(err)})
		Failure("tool_error", "SKILL_ENABLE_FAILED", errText(err))
		return
	}
	a.trace("skill", "skill_enabled", map[string]any{"skillId": skillID})
	Success(map[string]any{"enabled": skillID})
}
