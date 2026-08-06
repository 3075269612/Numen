package context

import (
	"fmt"
	"time"
)

// MessageRole is the canonical role taxonomy for agent messages.
type MessageRole string

const (
	RoleSystem    MessageRole = "system"
	RoleUser      MessageRole = "user"
	RoleAssistant MessageRole = "assistant"
	RoleTool      MessageRole = "tool"
)

// ToolCall describes one assistant tool invocation.
type ToolCall struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

// Attachment is a transient model-facing attachment. The body is intentionally
// not persisted; only request-round fields are carried.
type Attachment struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Ref       string `json:"ref,omitempty"`
	SizeBytes int64  `json:"sizeBytes,omitempty"`
	MimeType  string `json:"mimeType,omitempty"`
}

// ImagePart is the transient current-turn image body. It is never serialized.
type ImagePart struct {
	ID       string `json:"id"`
	MimeType string `json:"mimeType"`
	Data     []byte `json:"-"`
}

// Message is the smallest unit of conversation history.
type Message struct {
	ID          string       `json:"id"`
	Role        MessageRole  `json:"role"`
	Content     string       `json:"content"`
	ToolCalls   []ToolCall   `json:"toolCalls,omitempty"`
	ToolCallID  string       `json:"toolCallId,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
	ImageParts  []ImagePart  `json:"-"`
	CreatedAt   time.Time    `json:"createdAt"`
}

// ValidateMessage checks role and tool linkage invariants.
func ValidateMessage(m Message) error {
	if m.ID == "" {
		return fmt.Errorf("message id required")
	}
	switch m.Role {
	case RoleSystem, RoleUser, RoleAssistant, RoleTool:
	default:
		return fmt.Errorf("invalid message role %q", m.Role)
	}
	if m.Role == RoleTool && m.ToolCallID == "" {
		return fmt.Errorf("tool message requires toolCallId")
	}
	if m.Role == RoleAssistant {
		seen := map[string]bool{}
		for _, tc := range m.ToolCalls {
			if tc.ID == "" {
				return fmt.Errorf("assistant tool call requires id")
			}
			if seen[tc.ID] {
				return fmt.Errorf("duplicate tool call id %q", tc.ID)
			}
			seen[tc.ID] = true
		}
	}
	return nil
}
