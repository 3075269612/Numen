package memory

import (
	"errors"
	"fmt"
	"time"
)

// ErrNotFound is returned when a memory entry does not exist.
var ErrNotFound = errors.New("memory entry not found")

// MemoryCategory is the stable memory classification.
type MemoryCategory string

const (
	CategoryProfile      MemoryCategory = "PROFILE"
	CategoryPreference   MemoryCategory = "PREFERENCE"
	CategoryEvent        MemoryCategory = "EVENT"
	CategoryGoal         MemoryCategory = "GOAL"
	CategoryRelationship MemoryCategory = "RELATIONSHIP"
	CategorySummary      MemoryCategory = "SUMMARY"
)

// ParseMemoryCategory validates a category string.
func ParseMemoryCategory(s string) (MemoryCategory, bool) {
	switch MemoryCategory(s) {
	case CategoryProfile, CategoryPreference, CategoryEvent, CategoryGoal, CategoryRelationship, CategorySummary:
		return MemoryCategory(s), true
	default:
		return "", false
	}
}

// MemoryScope distinguishes global and role-scoped memory.
type MemoryScope string

const (
	ScopeGlobal MemoryScope = "global"
	ScopeRole   MemoryScope = "role"
)

// MemoryOutcome classifies the result of a memory write.
type MemoryOutcome string

const (
	OutcomeCreated   MemoryOutcome = "created"
	OutcomeUpdated   MemoryOutcome = "updated"
	OutcomeDuplicate MemoryOutcome = "duplicate"
)

// MemorySource is one provenance record for a memory fact.
type MemorySource struct {
	SessionID  string    `json:"sessionId,omitempty"`
	MessageID  string    `json:"messageId,omitempty"`
	TraceID    string    `json:"traceId"`
	RecordedAt time.Time `json:"recordedAt"`
}

// MemoryEntry is one persisted memory fact.
type MemoryEntry struct {
	MemoryID        string         `json:"memoryId"`
	UserID          string         `json:"userId"`
	RoleID          string         `json:"roleId"`
	Category        MemoryCategory `json:"category"`
	Scope           MemoryScope    `json:"scope"`
	Content         string         `json:"content"`
	SourceSessionID string         `json:"sourceSessionId,omitempty"`
	SourceMessageID string         `json:"sourceMessageId,omitempty"`
	SourceTraceID   string         `json:"sourceTraceId"`
	Sources         []MemorySource `json:"sources,omitempty"`
	Confidence      int            `json:"confidence"`
	Archived        bool           `json:"archived"`
	FilePath        string         `json:"filePath,omitempty"`
	CreatedAt       time.Time      `json:"createdAt"`
	UpdatedAt       time.Time      `json:"updatedAt,omitempty"`
}

// MemoryWriteRequest is a validated memory write command.
type MemoryWriteRequest struct {
	MemoryID        string         `json:"memoryId,omitempty"`
	UserID          string         `json:"userId,omitempty"`
	RoleID          string         `json:"roleId,omitempty"`
	Category        MemoryCategory `json:"category,omitempty"`
	Scope           MemoryScope    `json:"scope,omitempty"`
	Content         string         `json:"content,omitempty"`
	SourceSessionID string         `json:"sourceSessionId,omitempty"`
	SourceMessageID string         `json:"sourceMessageId,omitempty"`
	SourceTraceID   string         `json:"sourceTraceId,omitempty"`
	Confidence      int            `json:"confidence,omitempty"`
}

// Validate enforces write invariants.
func (r MemoryWriteRequest) Validate() error {
	if r.UserID == "" || r.RoleID == "" || r.Content == "" {
		return fmt.Errorf("userId, roleId, and content are required")
	}
	if _, ok := ParseMemoryCategory(string(r.Category)); !ok {
		return fmt.Errorf("invalid memory category %q", r.Category)
	}
	if r.Scope == "" {
		r.Scope = ScopeRole
	}
	if r.SourceTraceID == "" {
		return fmt.Errorf("sourceTraceId required")
	}
	if r.Confidence < 0 || r.Confidence > 100 {
		return fmt.Errorf("confidence must be 0..100")
	}
	return nil
}

// MemoryWriteResult is the outcome of one write.
type MemoryWriteResult struct {
	MemoryID    string        `json:"memoryId"`
	FilePath    string        `json:"filePath,omitempty"`
	Success     bool          `json:"success"`
	DuplicateOf string        `json:"duplicateOf,omitempty"`
	Outcome     MemoryOutcome `json:"outcome"`
	Similarity  float64       `json:"similarity,omitempty"`
	Confidence  int           `json:"confidence"`
	Error       string        `json:"error,omitempty"`
}

// MemoryUpdateRequest updates an existing memory fact without changing its id.
type MemoryUpdateRequest struct {
	MemoryID   string
	UserID     string
	Content    string
	Source     MemorySource
	Confidence int
}

// MemoryStore persists and queries memory entries.
type MemoryStore interface {
	Write(MemoryWriteRequest) (MemoryWriteResult, error)
	Update(MemoryUpdateRequest) (MemoryEntry, error)
	Archive(userID, memoryID string) (MemoryEntry, error)
	Read(userID, memoryID string) (MemoryEntry, error)
	Search(MemorySearchQuery) (MemorySearchResult, error)
}
