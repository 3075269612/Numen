package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"numen/internal/core/run"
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
	skillID := r.PathValue("skillId")
	doc, err := s.App.Skills.Load(skillID)
	if err != nil {
		s.trace("skill", "skill_view_failed", map[string]any{"skillId": skillID, "error": err.Error()})
		writeError(w, http.StatusNotFound, "not_found", "SKILL_NOT_FOUND", err.Error())
		return
	}
	source := skill.SkillSource{
		TraceID:    run.NewTraceID(),
		Action:     skill.SkillActionUse,
		RecordedAt: time.Now(),
	}
	if q := r.URL.Query(); q.Get("userId") != "" {
		source.UserID = q.Get("userId")
		source.SessionID = q.Get("sessionId")
		source.RoleID = q.Get("roleId")
	}
	_ = s.App.Skills.RecordUse(skillID, source)
	s.trace("skill", "skill_view", map[string]any{"skillId": skillID})
	writeSuccess(w, http.StatusOK, doc)
}

func (s *Server) handleSkillEnable(w http.ResponseWriter, r *http.Request) {
	s.handleSkillLifecycle(w, r, "enable", "")
}

func (s *Server) handleSkillPatch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Body string `json:"body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "BAD_BODY", err.Error())
		return
	}
	s.handleSkillLifecycle(w, r, "patch", body.Body)
}

func (s *Server) handleSkillArchive(w http.ResponseWriter, r *http.Request) {
	s.handleSkillLifecycle(w, r, "archive", "")
}

func (s *Server) handleSkillPin(w http.ResponseWriter, r *http.Request) {
	s.handleSkillLifecycle(w, r, "pin", "")
}

func (s *Server) handleSkillUnpin(w http.ResponseWriter, r *http.Request) {
	s.handleSkillLifecycle(w, r, "unpin", "")
}

func (s *Server) handleSkillLifecycle(w http.ResponseWriter, r *http.Request, op, body string) {
	if s.App.Skills == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "SKILL_STORE_UNAVAILABLE", "skill store not configured")
		return
	}
	skillID := r.PathValue("skillId")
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
	doc, err := s.App.Skills.Load(skillID)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "SKILL_NOT_FOUND", err.Error())
		return
	}
	validator := &skill.SourceTraceValidator{Traces: s.App.Traces}
	if op == "enable" {
		if doc.SourceTraceID != sourceTraceID {
			writeError(w, http.StatusForbidden, "denied", "SKILL_SOURCE_MISMATCH", "source trace does not match skill draft")
			return
		}
		if err := validator.ValidateSkillSource(sourceTraceID, id); err != nil {
			writeError(w, http.StatusForbidden, "denied", "SKILL_SOURCE_INVALID", err.Error())
			return
		}
	} else {
		if err := validator.ValidateSkillSourceForSkill(sourceTraceID, id, doc.SourceTraceIDs); err != nil {
			writeError(w, http.StatusForbidden, "denied", "SKILL_SOURCE_INVALID", err.Error())
			return
		}
	}
	var opErr error
	switch op {
	case "enable":
		opErr = s.App.Skills.Enable(skillID, sourceTraceID)
	case "patch":
		opErr = s.App.Skills.Patch(skill.SkillDocument{SkillID: skillID, Body: body}, sourceTraceID)
	case "archive":
		opErr = s.App.Skills.Archive(skillID, sourceTraceID)
	case "pin":
		opErr = s.App.Skills.Pin(skillID, sourceTraceID)
	case "unpin":
		opErr = s.App.Skills.Unpin(skillID, sourceTraceID)
	default:
		writeError(w, http.StatusBadRequest, "invalid", "INVALID_OP", "unknown lifecycle op")
		return
	}
	if opErr != nil {
		s.trace("skill", "skill_"+op+"_failed", map[string]any{"skillId": skillID, "error": opErr.Error()})
		writeError(w, http.StatusBadRequest, "invalid", "SKILL_"+op+"_FAILED", opErr.Error())
		return
	}
	s.trace("skill", "skill_"+op, map[string]any{"skillId": skillID})
	writeSuccess(w, http.StatusOK, map[string]any{"op": op, "skillId": skillID})
}

func (s *Server) handleSkillStats(w http.ResponseWriter, r *http.Request) {
	if s.App.Skills == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "SKILL_STORE_UNAVAILABLE", "skill store not configured")
		return
	}
	skillID := r.PathValue("skillId")
	stats, err := s.App.Skills.Stats(skillID)
	if err != nil {
		s.trace("skill", "skill_stats_failed", map[string]any{"skillId": skillID, "error": err.Error()})
		writeError(w, http.StatusNotFound, "not_found", "SKILL_NOT_FOUND", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, stats)
}

func (s *Server) handleSkillSimilar(w http.ResponseWriter, r *http.Request) {
	if s.App.Skills == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "SKILL_STORE_UNAVAILABLE", "skill store not configured")
		return
	}
	threshold := 0.75
	if raw := r.URL.Query().Get("threshold"); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err == nil && v > 0 && v <= 1 {
			threshold = v
		}
	}
	suggestions, err := s.App.Skills.Similar(threshold)
	if err != nil {
		s.trace("skill", "skill_similar_failed", map[string]any{"error": err.Error()})
		writeError(w, http.StatusInternalServerError, "tool_error", "SKILL_SIMILAR_FAILED", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, map[string]any{"threshold": threshold, "suggestions": suggestions})
}
