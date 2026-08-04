package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"numen/internal/core/governance"
	"numen/internal/core/memory"
	"numen/internal/core/run"
	"numen/internal/core/skill"
)

type automationWriteRequest struct {
	SourceTraceID string `json:"sourceTraceId"`
	UserID        string `json:"userId"`
	SessionID     string `json:"sessionId"`
	RoleID        string `json:"roleId"`
	MemoryWrites  []struct {
		Category string `json:"category"`
		Content  string `json:"content"`
	} `json:"memoryWrites"`
	SkillWrites []struct {
		SkillID     string `json:"skillId"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Body        string `json:"body"`
	} `json:"skillWrites"`
}

func (s *Server) handleAutomationWrite(w http.ResponseWriter, r *http.Request) {
	if s.App.Applier == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "EXPERIENCE_APPLIER_UNAVAILABLE", "experience applier not configured")
		return
	}
	var body automationWriteRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "BAD_BODY", err.Error())
		return
	}
	id := governance.Identity{UserID: body.UserID, SessionID: body.SessionID, RoleID: body.RoleID}
	if err := id.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", err.Error())
		return
	}
	validator := &skill.SourceTraceValidator{Traces: s.App.Traces}
	if err := validator.Validate(body.SourceTraceID, id); err != nil {
		s.traceAutomation(body, run.EventAutomationWriteDenied, "source trace validation failed: "+err.Error())
		writeError(w, http.StatusForbidden, "denied", "AUTOMATION_SOURCE_INVALID", err.Error())
		return
	}
	review := skill.ExperienceReview{
		ReviewID:      "automation-" + run.NewTraceID(),
		RunID:         body.SourceTraceID,
		SessionID:     body.SessionID,
		UserID:        body.UserID,
		RoleID:        body.RoleID,
		SourceTraceID: body.SourceTraceID,
		Status:        skill.ReviewPending,
		CreatedAt:     time.Now(),
	}
	for _, mw := range body.MemoryWrites {
		cat, ok := memory.ParseMemoryCategory(mw.Category)
		if !ok {
			s.traceAutomation(body, run.EventAutomationWriteDenied, "invalid memory category "+mw.Category)
			writeError(w, http.StatusBadRequest, "invalid", "INVALID_MEMORY_CATEGORY", "invalid memory category")
			return
		}
		review.MemoryWrites = append(review.MemoryWrites, memory.MemoryWriteRequest{
			UserID: body.UserID, RoleID: body.RoleID, Category: cat, Scope: memory.ScopeRole,
			Content: mw.Content, SourceSessionID: body.SessionID, SourceTraceID: body.SourceTraceID,
			Confidence: 80,
		})
	}
	for _, sw := range body.SkillWrites {
		review.SkillWrites = append(review.SkillWrites, skill.SkillWritePlan{
			SkillID: sw.SkillID, Name: sw.Name, Description: sw.Description,
			Body: sw.Body, SourceTraceID: body.SourceTraceID,
		})
	}
	s.traceAutomation(body, run.EventAutomationWriteStarted, "")
	res, err := s.App.Applier.Apply(review)
	if err != nil {
		s.traceAutomation(body, run.EventAutomationWriteDenied, err.Error())
		writeError(w, http.StatusForbidden, "denied", "AUTOMATION_CAPABILITY_DENIED", err.Error())
		return
	}
	s.traceAutomation(body, run.EventAutomationWriteFinished, "")
	writeSuccess(w, http.StatusOK, map[string]any{
		"status":          "succeeded",
		"memoriesWritten": res.MemoriesWritten,
		"skillsWritten":   res.SkillsWritten,
		"traceId":         body.SourceTraceID,
	})
}

func (s *Server) traceAutomation(body automationWriteRequest, eventType run.EventType, message string) {
	if s.App.Traces == nil {
		return
	}
	detail := map[string]any{"sourceTraceId": body.SourceTraceID, "user": body.UserID, "session": body.SessionID, "role": body.RoleID}
	if message != "" {
		detail["reason"] = message
	}
	_ = s.App.Traces.Append(run.Trace{
		TraceID:   run.NewTraceID(),
		RunID:     body.SourceTraceID,
		SessionID: body.SessionID,
		UserID:    body.UserID,
		RoleID:    body.RoleID,
		EventType: eventType,
		Kind:      "automation",
		Action:    string(eventType),
		Detail:    detail,
		Timestamp: time.Now(),
	})
}
