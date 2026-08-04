package httpapi

import (
	"net/http"

	"numen/internal/core/skill"
)

func (s *Server) handleSkillsIndex(w http.ResponseWriter, r *http.Request) {
	if s.App.Skills == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "SKILL_STORE_UNAVAILABLE", "skill store not configured")
		return
	}
	entries, err := s.App.Skills.Index()
	if err != nil {
		s.trace("skill", "skill_index_failed", map[string]any{"error": err.Error()})
		writeError(w, http.StatusInternalServerError, "tool_error", "SKILL_INDEX_FAILED", err.Error())
		return
	}
	s.trace("skill", "skill_index", map[string]any{"count": len(entries)})
	writeSuccess(w, http.StatusOK, map[string]any{"skills": entries})
}

func (s *Server) handleSkillGet(w http.ResponseWriter, r *http.Request) {
	if s.App.Skills == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "SKILL_STORE_UNAVAILABLE", "skill store not configured")
		return
	}
	doc, err := s.App.Skills.Load(r.PathValue("skillId"))
	if err != nil {
		s.trace("skill", "skill_view_failed", map[string]any{"skillId": r.PathValue("skillId"), "error": err.Error()})
		writeError(w, http.StatusNotFound, "not_found", "SKILL_NOT_FOUND", err.Error())
		return
	}
	s.trace("skill", "skill_view", map[string]any{"skillId": r.PathValue("skillId")})
	writeSuccess(w, http.StatusOK, doc)
}

func (s *Server) handleSkillEnable(w http.ResponseWriter, r *http.Request) {
	if s.App.Skills == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "SKILL_STORE_UNAVAILABLE", "skill store not configured")
		return
	}
	id, ok := s.requireQueryIdentity(w, r)
	if !ok {
		return
	}
	if !s.ownsSession(w, r, id, id.SessionID) {
		return
	}
	sourceTraceID := r.URL.Query().Get("sourceTraceId")
	if sourceTraceID == "" {
		writeError(w, http.StatusBadRequest, "invalid", "SOURCE_TRACE_MISSING", "sourceTraceId required")
		return
	}
	doc, err := s.App.Skills.Load(r.PathValue("skillId"))
	if err != nil || doc.SourceTraceID != sourceTraceID {
		writeError(w, http.StatusForbidden, "denied", "SKILL_SOURCE_MISMATCH", "source trace does not match skill draft")
		return
	}
	validator := &skill.SourceTraceValidator{Traces: s.App.Traces}
	if err := validator.ValidateSkillSource(sourceTraceID, id); err != nil {
		writeError(w, http.StatusForbidden, "denied", "SKILL_SOURCE_INVALID", err.Error())
		return
	}
	if err := s.App.Skills.Enable(r.PathValue("skillId"), sourceTraceID); err != nil {
		s.trace("skill", "skill_enable_failed", map[string]any{"skillId": r.PathValue("skillId"), "error": err.Error()})
		writeError(w, http.StatusBadRequest, "invalid", "SKILL_STATE_INVALID", err.Error())
		return
	}
	s.trace("skill", "skill_enabled", map[string]any{"skillId": r.PathValue("skillId")})
	writeSuccess(w, http.StatusOK, map[string]any{"enabled": r.PathValue("skillId")})
}
