// Package webui defines the local access token contract used by the browser
// entry point.
package webui

import (
	"fmt"

	"numen/internal/core/governance"
)

// LocalToken is one browser user's local access credential.
type LocalToken struct {
	UserID           string `json:"userId"`
	Operator         bool   `json:"operator"`
	DefaultSessionID string `json:"defaultSessionId,omitempty"`
	DefaultRoleID    string `json:"defaultRoleId,omitempty"`
	Enabled          *bool  `json:"enabled,omitempty"`
}

// UserProfile is the authenticated browser identity returned after login.
type UserProfile struct {
	UserID           string           `json:"userId"`
	Operator         bool             `json:"operator"`
	DefaultSessionID string           `json:"defaultSessionId,omitempty"`
	DefaultRoleID    string           `json:"defaultRoleId,omitempty"`
	Roles            []string         `json:"roles,omitempty"`
	SessionSummaries []SessionSummary `json:"sessions,omitempty"`
}

// SessionSummary is the browser-facing session list entry.
type SessionSummary struct {
	SessionID string `json:"sessionId"`
	UserID    string `json:"userId"`
	CreatedAt string `json:"createdAt,omitempty"`
	LastUsed  string `json:"lastUsed,omitempty"`
	Messages  int    `json:"messages"`
}

// TokenStore resolves local access tokens to user identities.
type TokenStore interface {
	Lookup(token string) (LocalToken, bool, error)
	List() ([]LocalToken, error)
}

// Validate checks token shape and user identity before acceptance.
func (t LocalToken) Validate() error {
	if t.UserID == "" {
		return fmt.Errorf("userId required")
	}
	if !governance.ValidID(t.UserID) {
		return fmt.Errorf("invalid userId %q", t.UserID)
	}
	if t.DefaultSessionID != "" && !governance.ValidID(t.DefaultSessionID) {
		return fmt.Errorf("invalid defaultSessionId %q", t.DefaultSessionID)
	}
	if t.DefaultRoleID != "" && !governance.ValidID(t.DefaultRoleID) {
		return fmt.Errorf("invalid defaultRoleId %q", t.DefaultRoleID)
	}
	return nil
}
