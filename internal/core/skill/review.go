package skill

import (
	"time"

	"numen/internal/core/memory"
)

// ReviewStatus is the lifecycle of one background review.
type ReviewStatus string

const (
	ReviewPending   ReviewStatus = "pending"
	ReviewRunning   ReviewStatus = "running"
	ReviewSucceeded ReviewStatus = "succeeded"
	ReviewFailed    ReviewStatus = "failed"
)

// ReviewTriggerKind distinguishes explicit and inferred review triggers.
type ReviewTriggerKind string

const (
	ReviewTriggerExplicit ReviewTriggerKind = "explicit"
	ReviewTriggerInferred ReviewTriggerKind = "inferred"
)

// SkillWritePlan is one draft skill produced by a review.
type SkillWritePlan struct {
	SkillID       string `json:"skillId"`
	Name          string `json:"name,omitempty"`
	Description   string `json:"description,omitempty"`
	Body          string `json:"body"`
	SourceTraceID string `json:"sourceTraceId,omitempty"`
}

// ExperienceReview is one background review result.
type ExperienceReview struct {
	ReviewID      string                      `json:"reviewId"`
	RunID         string                      `json:"runId"`
	SessionID     string                      `json:"sessionId"`
	UserID        string                      `json:"userId"`
	RoleID        string                      `json:"roleId"`
	SourceTraceID string                      `json:"sourceTraceId"`
	Status        ReviewStatus                `json:"status"`
	TriggerKind   ReviewTriggerKind           `json:"triggerKind,omitempty"`
	TriggerReason string                      `json:"triggerReason,omitempty"`
	MemoryWrites  []memory.MemoryWriteRequest `json:"memoryWrites,omitempty"`
	SkillWrites   []SkillWritePlan            `json:"skillWrites,omitempty"`
	Error         string                      `json:"error,omitempty"`
	CreatedAt     time.Time                   `json:"createdAt"`
	FinishedAt    time.Time                   `json:"finishedAt,omitempty"`
}

// ApplyResult reports how many review writes landed.
type ApplyResult struct {
	MemoriesWritten int
	SkillsWritten   int
}

// ExperienceApplier persists review memory and draft-skill writes.
type ExperienceApplier interface {
	Apply(ExperienceReview) (ApplyResult, error)
}

// ReviewStore persists background review records.
type ReviewStore interface {
	Save(ExperienceReview) error
	Get(reviewID string) (ExperienceReview, error)
	ListByRun(runID string) ([]ExperienceReview, error)
}
