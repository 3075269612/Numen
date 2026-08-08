package im

import "time"

// Direction is whether an IM message is inbound (user to agent) or outbound.
type Direction string

const (
	DirectionInbound  Direction = "inbound"
	DirectionOutbound Direction = "outbound"
)

// Message is one local IM gateway message.
type Message struct {
	MessageID  string    `json:"messageId"`
	AccountID  string    `json:"accountId"`
	Direction  Direction `json:"direction"`
	Content    string    `json:"content"`
	SessionID  string    `json:"sessionId,omitempty"`
	RoleID     string    `json:"roleId,omitempty"`
	RunID      string    `json:"runId,omitempty"`
	Status     string    `json:"status"`
	ApprovalID string    `json:"approvalId,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}
