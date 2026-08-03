package context

import "errors"

// Stable error codes shared by CLI, HTTP, and internal adapters.
const (
	CodeInvalidMessage      = "MESSAGE_INVALID"
	CodeSessionNotFound     = "SESSION_NOT_FOUND"
	CodeCheckpointNotFound  = "CHECKPOINT_NOT_FOUND"
	CodeSourceTraceMissing  = "SOURCE_TRACE_MISSING"
	CodeMemoryWriteRejected = "MEMORY_WRITE_REJECTED"
	CodeMemoryNotFound      = "MEMORY_NOT_FOUND"
	CodeSkillNotFound       = "SKILL_NOT_FOUND"
	CodeSkillStateInvalid   = "SKILL_STATE_INVALID"
	CodeReviewNotFound      = "REVIEW_NOT_FOUND"
)

var (
	// ErrNotFound is returned when a session, checkpoint, memory, skill, or review
	// record does not exist.
	ErrNotFound = errors.New("record not found")
)
