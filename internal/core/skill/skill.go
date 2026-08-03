package skill

import "errors"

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

// SkillIndexEntry is the lightweight prompt-facing skill description.
type SkillIndexEntry struct {
	SkillID       string      `json:"skillId"`
	Name          string      `json:"name"`
	Description   string      `json:"description"`
	Status        SkillStatus `json:"status"`
	Enabled       bool        `json:"enabled"`
	SourceTraceID string      `json:"sourceTraceId,omitempty"`
}

// SkillDocument is the full skill body loaded on demand.
type SkillDocument struct {
	SkillID       string      `json:"skillId"`
	Name          string      `json:"name"`
	Description   string      `json:"description"`
	Body          string      `json:"body"`
	Status        SkillStatus `json:"status"`
	SourceTraceID string      `json:"sourceTraceId,omitempty"`
}

// SkillStore manages skill index and full documents.
type SkillStore interface {
	Index() ([]SkillIndexEntry, error)
	Load(skillID string) (SkillDocument, error)
	CreateDraft(doc SkillDocument) error
	Enable(skillID, sourceTraceID string) error
	Disable(skillID, sourceTraceID string) error
}
