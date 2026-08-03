package approval

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

var ErrNotFound = errors.New("approval not found")

type Status string

const (
	StatusPending  Status = "pending"
	StatusApproved Status = "approved"
	StatusRejected Status = "rejected"
)

// Request is a human approval decision for a high-risk tool call.
type Request struct {
	ApprovalID string    `json:"approvalId"`
	RunID      string    `json:"runId"`
	CallID     string    `json:"callId"`
	UserID     string    `json:"userId"`
	RiskLevel  string    `json:"riskLevel"`
	Status     Status    `json:"status"`
	DecidedBy  string    `json:"decidedBy,omitempty"`
	DecidedAt  time.Time `json:"decidedAt,omitempty"`
	TraceID    string    `json:"traceId,omitempty"`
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
