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
	Confidence      int            `json:"confidence"`
	Archived        bool           `json:"archived"`
	FilePath        string         `json:"filePath,omitempty"`
	CreatedAt       time.Time      `json:"createdAt"`
}

// MemoryWriteRequest is a validated memory write command.
type MemoryWriteRequest struct {
	MemoryID        string
	UserID          string
	RoleID          string
	Category        MemoryCategory
	Scope           MemoryScope
	Content         string
	SourceSessionID string
	SourceMessageID string
	SourceTraceID   string
	Confidence      int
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
	MemoryID    string `json:"memoryId"`
	FilePath    string `json:"filePath,omitempty"`
	Success     bool   `json:"success"`
	DuplicateOf string `json:"duplicateOf,omitempty"`
	Error       string `json:"error,omitempty"`
}

// MemoryStore persists and queries memory entries.
type MemoryStore interface {
	Write(MemoryWriteRequest) (MemoryWriteResult, error)
	Archive(userID, memoryID string) (MemoryEntry, error)
	Read(userID, memoryID string) (MemoryEntry, error)
	Search(MemorySearchQuery) (MemorySearchResult, error)
}
