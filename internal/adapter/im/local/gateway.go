package local

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"numen/internal/core/governance"
	coreim "numen/internal/core/im"
)

var (
	ErrNotBound        = errors.New("im account not bound")
	ErrAlreadyBound    = errors.New("im account already bound")
	ErrBindingExpired  = errors.New("binding code expired")
	ErrBindingConflict = errors.New("binding code conflict")
)

// Gateway owns the local IM binding and message lifecycle.
type Gateway struct {
	Bindings coreim.BindingStore
	Messages coreim.MessageStore
	Now      func() time.Time
}

func (g *Gateway) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

// StartBinding creates a short-lived QR binding code for an account.
func (g *Gateway) StartBinding(accountID, userID string) (coreim.Binding, error) {
	if !governance.ValidID(accountID) || !governance.ValidID(userID) {
		return coreim.Binding{}, errors.New("invalid accountId or userId")
	}
	if b, err := g.Bindings.GetByAccount(accountID); err == nil {
		if b.Active || b.Status == coreim.StatusPending {
			return coreim.Binding{}, ErrAlreadyBound
		}
	}
	if bound, err := g.Bindings.ListByUser(userID); err == nil && len(bound) > 0 {
		return coreim.Binding{}, ErrAlreadyBound
	}
	code := newBindingCode()
	b := coreim.Binding{
		AccountID: accountID,
		UserID:    userID,
		Code:      code,
		ExpiresAt: g.now().Add(5 * time.Minute),
		Status:    coreim.StatusPending,
		Active:    false,
	}
	if err := g.Bindings.Create(b); err != nil {
		return coreim.Binding{}, err
	}
	return b, nil
}

// ConfirmBinding completes a scan-based binding using the QR code.
func (g *Gateway) ConfirmBinding(accountID, code string) (coreim.Binding, error) {
	b, err := g.Bindings.GetByCode(code)
	if err != nil {
		return coreim.Binding{}, ErrBindingExpired
	}
	if b.AccountID != accountID {
		return coreim.Binding{}, ErrBindingConflict
	}
	if b.Active || b.Status == coreim.StatusConfirmed {
		return coreim.Binding{}, ErrAlreadyBound
	}
	if b.ExpiresAt.Before(g.now()) {
		b.Status = coreim.StatusExpired
		_ = g.Bindings.Update(b)
		return coreim.Binding{}, ErrBindingExpired
	}
	b.Status = coreim.StatusConfirmed
	b.Active = true
	b.BoundAt = g.now()
	if err := g.Bindings.Update(b); err != nil {
		return coreim.Binding{}, err
	}
	return b, nil
}

// AppendInbound records a user message entering the gateway.
func (g *Gateway) AppendInbound(accountID, content, sessionID, roleID string) (coreim.Message, error) {
	m := coreim.Message{
		AccountID: accountID,
		Direction: coreim.DirectionInbound,
		Content:   content,
		SessionID: sessionID,
		RoleID:    roleID,
		Status:    "queued",
	}
	if err := g.Messages.Append(m); err != nil {
		return coreim.Message{}, err
	}
	return m, nil
}

// AppendOutbound records an agent reply and optionally an approval hint.
func (g *Gateway) AppendOutbound(accountID, content, sessionID, roleID, runID, approvalID string) (coreim.Message, error) {
	m := coreim.Message{
		AccountID:  accountID,
		Direction:  coreim.DirectionOutbound,
		Content:    content,
		SessionID:  sessionID,
		RoleID:     roleID,
		RunID:      runID,
		Status:     "sent",
		ApprovalID: approvalID,
	}
	if err := g.Messages.Append(m); err != nil {
		return coreim.Message{}, err
	}
	return m, nil
}

func newBindingCode() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("bind_%s", hex.EncodeToString(b))
}
