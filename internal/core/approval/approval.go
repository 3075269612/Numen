package approval

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"numen/internal/core/entry"
)

var ErrNotFound = errors.New("approval not found")

type Status string

const (
	StatusPending  Status = "pending"
	StatusApproved Status = "approved"
	StatusRejected Status = "rejected"
	StatusDenied   Status = "denied"
)

// Request is a human approval decision for a high-risk tool call.
type Request struct {
	ApprovalID  string       `json:"approvalId"`
	RunID       string       `json:"runId"`
	SessionID   string       `json:"sessionId,omitempty"`
	RoleID      string       `json:"roleId,omitempty"`
	Entry       entry.Source `json:"entry,omitempty"`
	CallID      string       `json:"callId"`
	UserID      string       `json:"userId"`
	RiskLevel   string       `json:"riskLevel"`
	GateEnabled bool         `json:"gateEnabled,omitempty"`
	Approvers   []string     `json:"approvers,omitempty"`
	Status      Status       `json:"status"`
	DecidedBy   string       `json:"decidedBy,omitempty"`
	DecidedAt   time.Time    `json:"decidedAt,omitempty"`
	TraceID     string       `json:"traceId,omitempty"`
}

// CanDecide reports whether a user is in the configured approver list.
func (r Request) CanDecide(by string) bool {
	if !r.GateEnabled {
		return false
	}
	for _, a := range r.Approvers {
		if a == by {
			return true
		}
	}
	return false
}

// Store persists approval requests in every storage mode.
type Store interface {
	Create(Request) error
	Get(approvalID string) (Request, error)
	GetByCallID(callID string) (Request, error)
	List(status string) ([]Request, error)
	Update(Request) error
}

func NewID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return fmt.Sprintf("approval_%s", hex.EncodeToString(b))
}
