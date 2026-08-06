package cli

import (
	"time"

	"numen/internal/core/governance"
	"numen/internal/core/run"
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

// SkillView prints one full skill document and records a usage event.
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
	_ = a.Skills.RecordUse(skillID, skill.SkillSource{
		TraceID:    run.NewTraceID(),
		Action:     skill.SkillActionUse,
		RecordedAt: time.Now(),
	})
	a.trace("skill", "skill_view", map[string]any{"skillId": skillID})
	Success(doc)
}

// SkillEnable activates a skill using a real source trace.
func (a *App) SkillEnable(skillID, sourceTraceID, userID, sessionID, roleID string) {
	a.skillLifecycle(skillID, sourceTraceID, userID, sessionID, roleID, "enable", "")
}

// SkillPatch updates a skill body using an authorized source trace.
func (a *App) SkillPatch(skillID, sourceTraceID, userID, sessionID, roleID, body string) {
	a.skillLifecycle(skillID, sourceTraceID, userID, sessionID, roleID, "patch", body)
}

// SkillArchive archives a skill using an authorized source trace.
func (a *App) SkillArchive(skillID, sourceTraceID, userID, sessionID, roleID string) {
	a.skillLifecycle(skillID, sourceTraceID, userID, sessionID, roleID, "archive", "")
}

// SkillPin pins a skill using an authorized source trace.
func (a *App) SkillPin(skillID, sourceTraceID, userID, sessionID, roleID string) {
	a.skillLifecycle(skillID, sourceTraceID, userID, sessionID, roleID, "pin", "")
}

// SkillUnpin unpins a skill using an authorized source trace.
func (a *App) SkillUnpin(skillID, sourceTraceID, userID, sessionID, roleID string) {
	a.skillLifecycle(skillID, sourceTraceID, userID, sessionID, roleID, "unpin", "")
}

func (a *App) skillLifecycle(skillID, sourceTraceID, userID, sessionID, roleID, op, body string) {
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
	if err != nil {
		Failure("not_found", "SKILL_NOT_FOUND", errText(err))
		return
	}
	validator := &skill.SourceTraceValidator{Traces: a.Traces}
	if op == "enable" {
		if doc.SourceTraceID != sourceTraceID {
			Failure("denied", "SKILL_SOURCE_MISMATCH", "source trace does not match skill draft")
			return
		}
		if err := validator.ValidateSkillSource(sourceTraceID, id); err != nil {
			Failure("denied", "SKILL_SOURCE_INVALID", err.Error())
			return
		}
	} else {
		if err := validator.ValidateSkillSourceForSkill(sourceTraceID, id, doc.SourceTraceIDs); err != nil {
			Failure("denied", "SKILL_SOURCE_INVALID", err.Error())
			return
		}
	}
	var opErr error
	switch op {
	case "enable":
		opErr = a.Skills.Enable(skillID, sourceTraceID)
	case "patch":
		opErr = a.Skills.Patch(skill.SkillDocument{SkillID: skillID, Body: body}, sourceTraceID)
	case "archive":
		opErr = a.Skills.Archive(skillID, sourceTraceID)
	case "pin":
		opErr = a.Skills.Pin(skillID, sourceTraceID)
	case "unpin":
		opErr = a.Skills.Unpin(skillID, sourceTraceID)
	default:
		Failure("invalid", "INVALID_OP", "unknown lifecycle op")
		return
	}
	if opErr != nil {
		a.trace("skill", "skill_"+op+"_failed", map[string]any{"skillId": skillID, "error": errText(opErr)})
		Failure("tool_error", "SKILL_"+op+"_FAILED", errText(opErr))
		return
	}
	a.trace("skill", "skill_"+op, map[string]any{"skillId": skillID})
	Success(map[string]any{"op": op, "skillId": skillID})
}

// SkillStats prints one skill or all skill statistics.
func (a *App) SkillStats(skillID string) {
	if a.Skills == nil {
		Failure("tool_error", "SKILL_STORE_UNAVAILABLE", "skill store not configured")
		return
	}
	if skillID != "" {
		stats, err := a.Skills.Stats(skillID)
		if err != nil {
			a.trace("skill", "skill_stats_failed", map[string]any{"skillId": skillID, "error": errText(err)})
			Failure("not_found", "SKILL_NOT_FOUND", errText(err))
			return
		}
		Success(stats)
		return
	}
	entries, err := a.Skills.Index()
	if err != nil {
		a.trace("skill", "skill_stats_failed", map[string]any{"error": errText(err)})
		Failure("tool_error", "SKILL_INDEX_FAILED", errText(err))
		return
	}
	all := make([]skill.SkillStats, 0, len(entries))
	for _, e := range entries {
		if stats, serr := a.Skills.Stats(e.SkillID); serr == nil {
			all = append(all, stats)
		}
	}
	Success(map[string]any{"skills": all})
}

// SkillSimilar prints read-only similar skill suggestions.
func (a *App) SkillSimilar(threshold float64) {
	if a.Skills == nil {
		Failure("tool_error", "SKILL_STORE_UNAVAILABLE", "skill store not configured")
		return
	}
	if threshold <= 0 || threshold > 1 {
		threshold = 0.75
	}
	suggestions, err := a.Skills.Similar(threshold)
	if err != nil {
		a.trace("skill", "skill_similar_failed", map[string]any{"error": errText(err)})
		Failure("tool_error", "SKILL_SIMILAR_FAILED", errText(err))
		return
	}
	Success(map[string]any{"threshold": threshold, "suggestions": suggestions})
}
