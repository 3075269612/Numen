package governance

import (
	"fmt"
	"regexp"
)

// scopeIDRe is the path-safe identifier rule shared by user, session, and role.
var scopeIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Identity is the per-run identity triple required by the governance spec.
type Identity struct {
	UserID    string `json:"userId"`
	SessionID string `json:"sessionId"`
	RoleID    string `json:"roleId"`
}

// ValidID reports whether an identifier is path-safe.
func ValidID(id string) bool {
	return scopeIDRe.MatchString(id)
}

// Validate rejects missing, overlong, or path-like identity fields.
func (id Identity) Validate() error {
	if !ValidID(id.UserID) {
		return fmt.Errorf("invalid userId")
	}
	if !ValidID(id.SessionID) {
		return fmt.Errorf("invalid sessionId")
	}
	if !ValidID(id.RoleID) {
		return fmt.Errorf("invalid roleId")
	}
	return nil
}

// Matches reports whether two identities are identical.
func (id Identity) Matches(other Identity) bool {
	return id.UserID == other.UserID && id.SessionID == other.SessionID && id.RoleID == other.RoleID
}

// Owns reports whether the owner identity matches the requesting identity.
func Owns(owner, request Identity) error {
	if err := request.Validate(); err != nil {
		return err
	}
	if !owner.Matches(request) {
		return fmt.Errorf("request identity does not match resource ownership")
	}
	return nil
}
