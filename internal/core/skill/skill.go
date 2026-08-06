package skill

import (
	"errors"
	"time"
)

// ErrNotFound is returned when a skill or review does not exist.
var ErrNotFound = errors.New("skill not found")

// SkillStatus controls skill visibility in prompts.
type SkillStatus string

const (
	SkillDraft    SkillStatus = "draft"
	SkillDisabled SkillStatus = "disabled"
	SkillActive   SkillStatus = "active"
	SkillArchived SkillStatus = "archived"
)

// SkillSourceAction names one recorded skill provenance event.
type SkillSourceAction string

const (
	SkillActionDraft   SkillSourceAction = "draft"
	SkillActionUse     SkillSourceAction = "use"
	SkillActionEnable  SkillSourceAction = "enable"
	SkillActionDisable SkillSourceAction = "disable"
	SkillActionPatch   SkillSourceAction = "patch"
	SkillActionArchive SkillSourceAction = "archive"
	SkillActionPin     SkillSourceAction = "pin"
	SkillActionUnpin   SkillSourceAction = "unpin"
)

// SkillSource is one provenance record for a skill event.
type SkillSource struct {
	UserID     string            `json:"userId,omitempty"`
	SessionID  string            `json:"sessionId,omitempty"`
	RoleID     string            `json:"roleId,omitempty"`
	TraceID    string            `json:"traceId"`
	Action     SkillSourceAction `json:"action,omitempty"`
	RecordedAt time.Time         `json:"recordedAt,omitempty"`
}

// SkillStats aggregates skill usage and lifecycle counters.
type SkillStats struct {
	SkillID      string        `json:"skillId"`
	UseCount     int           `json:"useCount,omitempty"`
	PatchCount   int           `json:"patchCount,omitempty"`
	ArchiveCount int           `json:"archiveCount,omitempty"`
	EnableCount  int           `json:"enableCount,omitempty"`
	PinCount     int           `json:"pinCount,omitempty"`
	LastUsedAt   time.Time     `json:"lastUsedAt,omitempty"`
	Pinned       bool          `json:"pinned"`
	Sources      []SkillSource `json:"sources,omitempty"`
}

// SkillIndexEntry is the lightweight prompt-facing skill description.
type SkillIndexEntry struct {
	SkillID       string      `json:"skillId"`
	Name          string      `json:"name"`
	Description   string      `json:"description"`
	Status        SkillStatus `json:"status"`
	Enabled       bool        `json:"enabled"`
	Pinned        bool        `json:"pinned"`
	SourceTraceID string      `json:"sourceTraceId,omitempty"`
	UseCount      int         `json:"useCount,omitempty"`
	LastUsedAt    time.Time   `json:"lastUsedAt,omitempty"`
}

// SkillDocument is the full skill body loaded on demand.
type SkillDocument struct {
	SkillID        string      `json:"skillId"`
	Name           string      `json:"name"`
	Description    string      `json:"description"`
	Body           string      `json:"body"`
	Status         SkillStatus `json:"status"`
	Enabled        bool        `json:"enabled"`
	Pinned         bool        `json:"pinned"`
	SourceTraceID  string      `json:"sourceTraceId,omitempty"`
	SourceTraceIDs []string    `json:"sourceTraceIds,omitempty"`
}

// SkillSimilaritySuggestion is one read-only archive/merge suggestion.
type SkillSimilaritySuggestion struct {
	SkillA          string  `json:"skillA"`
	SkillB          string  `json:"skillB"`
	Score           float64 `json:"score"`
	SuggestedAction string  `json:"suggestedAction"`
	Reason          string  `json:"reason"`
}

// SkillStore manages skill index and full documents.
type SkillStore interface {
	Index() ([]SkillIndexEntry, error)
	Load(skillID string) (SkillDocument, error)
	CreateDraft(doc SkillDocument) error
	Enable(skillID, sourceTraceID string) error
	Disable(skillID, sourceTraceID string) error
	Patch(doc SkillDocument, sourceTraceID string) error
	Archive(skillID, sourceTraceID string) error
	Pin(skillID, sourceTraceID string) error
	Unpin(skillID, sourceTraceID string) error
	Stats(skillID string) (SkillStats, error)
	RecordUse(skillID string, source SkillSource) error
	Similar(threshold float64) ([]SkillSimilaritySuggestion, error)
}
