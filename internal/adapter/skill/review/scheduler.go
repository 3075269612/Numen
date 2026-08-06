package review

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	corectx "numen/internal/core/context"
	"numen/internal/core/memory"
	"numen/internal/core/run"
	"numen/internal/core/skill"
)

// Scheduler triggers a background review when a run finishes.
type Scheduler struct {
	Reviews  skill.ReviewStore
	Applier  skill.ExperienceApplier
	Traces   run.TraceStore
	Client   corectx.ModelClient
	Enabled  bool
	RoleID   string
	Policy   *ReviewConfig
	Sessions corectx.SessionStore
	OnTrace  func(run.Trace)
}

// OnRunFinished is called by the run lifecycle after a terminal state.
func (s *Scheduler) OnRunFinished(r run.Run) {
	if !s.Enabled || s.Reviews == nil || s.Applier == nil {
		return
	}
	policy := DefaultReviewConfig()
	if s.Policy != nil {
		policy = *s.Policy
		policy.Normalize()
	}
	if !policy.Enabled {
		return
	}
	var messages []corectx.Message
	if s.Sessions != nil {
		messages, _ = s.Sessions.LoadMessages(string(r.SessionID))
	}
	decision := policy.Decide(r, messages)
	if !decision.Trigger {
		s.traceSkip(r, "below thresholds and no explicit signal")
		return
	}
	roleID := s.RoleID
	if roleID == "" {
		roleID = string(r.RoleID)
	}
	if roleID == "" {
		roleID = "default"
	}
	sourceTraceID := s.reviewSourceTraceID(r)
	confidence := policy.InferredConfidence
	if decision.Kind == skill.ReviewTriggerExplicit {
		confidence = policy.ExplicitConfidence
	}
	memoryWrites, skillWrites := s.reviewPlans(r, roleID, confidence, messages, sourceTraceID)
	s.traceTriggered(r, decision)
	review := skill.ExperienceReview{
		ReviewID:      fmt.Sprintf("review-%s", r.RunID),
		RunID:         string(r.RunID),
		SessionID:     string(r.SessionID),
		UserID:        string(r.UserID),
		RoleID:        roleID,
		SourceTraceID: sourceTraceID,
		Status:        skill.ReviewPending,
		TriggerKind:   decision.Kind,
		TriggerReason: decision.Reason,
		MemoryWrites:  memoryWrites,
		SkillWrites:   skillWrites,
		CreatedAt:     time.Now(),
	}
	_ = s.Reviews.Save(review)
	_ = s.trace(review, run.EventBackgroundReviewStarted, map[string]any{
		"runId": string(r.RunID), "reviewId": review.ReviewID,
		"triggerKind": decision.Kind, "triggerReason": decision.Reason,
	})
	s.execute(review)
}

type reviewPayload struct {
	MemoryWrites []struct {
		Category string `json:"category"`
		Content  string `json:"content"`
	} `json:"memory_writes"`
	SkillWrites []struct {
		SkillID     string `json:"skill_id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Body        string `json:"body"`
	} `json:"skill_writes"`
}

func (s *Scheduler) reviewPlans(r run.Run, roleID string, confidence int, messages []corectx.Message, sourceTraceID string) ([]memory.MemoryWriteRequest, []skill.SkillWritePlan) {
	var memoryWrites []memory.MemoryWriteRequest
	var skillWrites []skill.SkillWritePlan
	if s.Client != nil {
		prompt := "请复盘本次运行，输出 JSON：{\"memory_writes\":[{\"category\":\"EVENT\",\"content\":\"...\"}],\"skill_writes\":[{\"skill_id\":\"...\",\"name\":\"...\",\"description\":\"...\",\"body\":\"...\"}]}\n运行摘要：" + fmt.Sprintf("run %s status %s", r.RunID, r.Status)
		if reviewContext := formatReviewMessages(messages); reviewContext != "" {
			prompt += "\n会话消息：\n" + reviewContext
		}
		resp, err := s.Client.Chat(context.Background(), corectx.ChatRequest{
			Messages:  []corectx.Message{{ID: "review", Role: corectx.RoleUser, Content: prompt}},
			MaxTokens: 2048,
		})
		if err == nil {
			var payload reviewPayload
			if json.Unmarshal([]byte(resp.Content), &payload) == nil {
				for _, w := range payload.MemoryWrites {
					if cat, ok := memory.ParseMemoryCategory(w.Category); ok && w.Content != "" {
						memoryWrites = append(memoryWrites, memory.MemoryWriteRequest{
							UserID: string(r.UserID), RoleID: roleID, Category: cat, Scope: memory.ScopeRole,
							Content: w.Content, SourceSessionID: string(r.SessionID),
							SourceTraceID: sourceTraceID, Confidence: confidence,
						})
					}
				}
				for _, w := range payload.SkillWrites {
					if w.SkillID == "" || w.Body == "" {
						continue
					}
					skillWrites = append(skillWrites, skill.SkillWritePlan{
						SkillID: w.SkillID, Name: w.Name, Description: w.Description,
						Body: w.Body, SourceTraceID: sourceTraceID,
					})
				}
			}
		}
	}
	if len(memoryWrites) == 0 {
		memoryWrites = append(memoryWrites, memory.MemoryWriteRequest{
			UserID: string(r.UserID), RoleID: roleID, Category: memory.CategorySummary,
			Scope: memory.ScopeRole, Content: fmt.Sprintf("run %s finished with status %s", r.RunID, r.Status),
			SourceSessionID: string(r.SessionID), SourceTraceID: sourceTraceID, Confidence: confidence,
		})
	}
	return memoryWrites, skillWrites
}

func (s *Scheduler) reviewSourceTraceID(r run.Run) string {
	if s.Traces != nil {
		if traces, err := s.Traces.ListByRun(string(r.RunID)); err == nil {
			for _, tr := range traces {
				if tr.EventType == run.EventRunStarted || tr.Action == "run_started" {
					return tr.TraceID
				}
			}
		}
	}
	return r.TraceID
}

func formatReviewMessages(messages []corectx.Message) string {
	var b strings.Builder
	count := 0
	for _, m := range messages {
		if m.Role != corectx.RoleUser && m.Role != corectx.RoleAssistant {
			continue
		}
		b.WriteString(string(m.Role))
		b.WriteString(": ")
		b.WriteString(strings.TrimSpace(m.Content))
		b.WriteString("\n")
		count++
		if count >= 20 {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

func (s *Scheduler) traceSkip(r run.Run, reason string) {
	if s.Traces == nil {
		return
	}
	tr := run.Trace{
		TraceID:   run.NewTraceID(),
		RunID:     string(r.RunID),
		SessionID: string(r.SessionID),
		UserID:    string(r.UserID),
		RoleID:    string(r.RoleID),
		Kind:      "review",
		Action:    run.ReviewSkipped,
		Detail:    map[string]any{"reason": reason},
		Timestamp: time.Now(),
	}
	if err := s.Traces.Append(tr); err == nil && s.OnTrace != nil {
		s.OnTrace(tr)
	}
}

func (s *Scheduler) traceTriggered(r run.Run, decision TriggerDecision) {
	if s.Traces == nil {
		return
	}
	tr := run.Trace{
		TraceID:   run.NewTraceID(),
		RunID:     string(r.RunID),
		SessionID: string(r.SessionID),
		UserID:    string(r.UserID),
		RoleID:    string(r.RoleID),
		Kind:      "review",
		Action:    run.ReviewTriggered,
		Detail: map[string]any{
			"triggerKind":   decision.Kind,
			"triggerReason": decision.Reason,
		},
		Timestamp: time.Now(),
	}
	if err := s.Traces.Append(tr); err == nil && s.OnTrace != nil {
		s.OnTrace(tr)
	}
}

func (s *Scheduler) execute(review skill.ExperienceReview) {
	review.Status = skill.ReviewRunning
	_ = s.Reviews.Save(review)
	if _, err := s.Applier.Apply(review); err != nil {
		review.Status = skill.ReviewFailed
		review.Error = err.Error()
	} else {
		review.Status = skill.ReviewSucceeded
	}
	review.FinishedAt = time.Now()
	_ = s.Reviews.Save(review)
	_ = s.trace(review, run.EventBackgroundReviewFinished, map[string]any{"reviewId": review.ReviewID, "status": string(review.Status), "error": review.Error})
}

func (s *Scheduler) trace(review skill.ExperienceReview, eventType run.EventType, payload map[string]any) error {
	if s.Traces == nil {
		return nil
	}
	tr := run.Trace{
		TraceID:   run.NewTraceID(),
		RunID:     review.RunID,
		SessionID: review.SessionID,
		UserID:    review.UserID,
		Step:      -1,
		EventType: eventType,
		Payload:   payload,
		Kind:      "review",
		Action:    string(eventType),
		Detail:    payload,
		Timestamp: time.Now(),
	}
	if err := s.Traces.Append(tr); err != nil {
		return err
	}
	if s.OnTrace != nil {
		s.OnTrace(tr)
	}
	return nil
}
