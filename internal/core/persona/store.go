package persona

// PersonaStore persists user-owned role cards and style entries.
type PersonaStore interface {
	SaveRoleCard(RoleCard) error
	GetRoleCard(userID, roleID string) (RoleCard, error)
	ListRoleCards(userID string) ([]RoleCard, error)
	SaveStyleEntry(StyleEntry) error
	GetStyleEntry(userID, styleID string) (StyleEntry, error)
	ListStyleEntries(userID string) ([]StyleEntry, error)
}
