package memory

import (
	"fmt"
	"regexp"
)

var scopeIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// ValidScopeID reports whether an identity can be used as a memory path segment.
func ValidScopeID(s string) bool {
	return scopeIDRe.MatchString(s)
}

// ValidateScopeIDs rejects path-like user, role, and category identifiers.
func ValidateScopeIDs(userID, roleID string, category MemoryCategory) error {
	if !ValidScopeID(userID) {
		return fmt.Errorf("invalid userId")
	}
	if !ValidScopeID(roleID) {
		return fmt.Errorf("invalid roleId")
	}
	if _, ok := ParseMemoryCategory(string(category)); !ok {
		return fmt.Errorf("invalid category")
	}
	return nil
}
