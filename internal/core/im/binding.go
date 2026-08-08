// Package im defines the local IM gateway contracts used by Numen.
package im

import (
	"fmt"
	"time"

	"numen/internal/core/governance"
)

// Status is the lifecycle state of a QR binding code.
type Status string

const (
	StatusPending   Status = "pending"
	StatusConfirmed Status = "confirmed"
	StatusExpired   Status = "expired"
)

// Binding links one local IM account to one local user identity.
type Binding struct {
	AccountID        string    `json:"accountId"`
	UserID           string    `json:"userId,omitempty"`
	Code             string    `json:"code,omitempty"`
	ExpiresAt        time.Time `json:"expiresAt,omitempty"`
	Status           Status    `json:"status"`
	BoundAt          time.Time `json:"boundAt,omitempty"`
	DefaultSessionID string    `json:"defaultSessionId,omitempty"`
	DefaultRoleID    string    `json:"defaultRoleId,omitempty"`
	CurrentSessionID string    `json:"currentSessionId,omitempty"`
	CurrentRoleID    string    `json:"currentRoleId,omitempty"`
	Active           bool      `json:"active"`
}

// QRCodePayload is the scannable payload for one binding request.
type QRCodePayload string

// NewQRCodePayload builds the canonical local IM binding payload.
func NewQRCodePayload(code string) QRCodePayload {
	return QRCodePayload("numen-im://bind/" + code)
}

// Validate checks identifiers and lifecycle state.
func (b Binding) Validate() error {
	if b.AccountID == "" {
		return fmt.Errorf("accountId required")
	}
	if !governance.ValidID(b.AccountID) {
		return fmt.Errorf("invalid accountId %q", b.AccountID)
	}
	if b.UserID != "" && !governance.ValidID(b.UserID) {
		return fmt.Errorf("invalid userId %q", b.UserID)
	}
	return nil
}
