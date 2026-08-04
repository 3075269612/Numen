package artifact

import "time"

// ToolArtifact holds an externalized oversized tool result.
type ToolArtifact struct {
	ArtifactID  string    `json:"artifactId"`
	CallID      string    `json:"callId"`
	ToolName    string    `json:"toolName"`
	UserID      string    `json:"userId,omitempty"`
	SessionID   string    `json:"sessionId,omitempty"`
	RoleID      string    `json:"roleId,omitempty"`
	ContentType string    `json:"contentType,omitempty"`
	SizeBytes   int64     `json:"sizeBytes"`
	Content     string    `json:"content"`
	CreatedAt   time.Time `json:"createdAt"`
}

// Store persists and retrieves tool artifacts.
type Store interface {
	Create(ToolArtifact) error
	Get(id string) (ToolArtifact, error)
	FindByCall(callID string) (ToolArtifact, error)
}
