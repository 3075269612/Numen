package memory

import (
	"sort"
	"sync"

	"numen/internal/core/persona"
)

// Store keeps role cards and style entries in process memory.
type Store struct {
	mu     sync.RWMutex
	roles  map[string]persona.RoleCard
	styles map[string]persona.StyleEntry
}

func New() *Store {
	return &Store{
		roles:  map[string]persona.RoleCard{},
		styles: map[string]persona.StyleEntry{},
	}
}

func (s *Store) SaveRoleCard(card persona.RoleCard) error {
	if !persona.ValidID(card.UserID) || !persona.ValidID(card.RoleID) {
		return persona.ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roles[roleKey(card.UserID, card.RoleID)] = card
	return nil
}

func (s *Store) GetRoleCard(userID, roleID string) (persona.RoleCard, error) {
	if !persona.ValidID(userID) || !persona.ValidID(roleID) {
		return persona.RoleCard{}, persona.ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	card, ok := s.roles[roleKey(userID, roleID)]
	if !ok {
		return persona.RoleCard{}, persona.ErrNotFound
	}
	return card, nil
}

func (s *Store) ListRoleCards(userID string) ([]persona.RoleCard, error) {
	if !persona.ValidID(userID) {
		return nil, persona.ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]persona.RoleCard, 0)
	for k, card := range s.roles {
		if keyUser(k) == userID {
			out = append(out, card)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RoleID < out[j].RoleID })
	return out, nil
}

func (s *Store) SaveStyleEntry(style persona.StyleEntry) error {
	if !persona.ValidID(style.UserID) || !persona.ValidID(style.StyleID) {
		return persona.ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.styles[styleKey(style.UserID, style.StyleID)] = style
	return nil
}

func (s *Store) GetStyleEntry(userID, styleID string) (persona.StyleEntry, error) {
	if !persona.ValidID(userID) || !persona.ValidID(styleID) {
		return persona.StyleEntry{}, persona.ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	style, ok := s.styles[styleKey(userID, styleID)]
	if !ok {
		return persona.StyleEntry{}, persona.ErrNotFound
	}
	return style, nil
}

func (s *Store) ListStyleEntries(userID string) ([]persona.StyleEntry, error) {
	if !persona.ValidID(userID) {
		return nil, persona.ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]persona.StyleEntry, 0)
	for k, style := range s.styles {
		if keyUser(k) == userID {
			out = append(out, style)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StyleID < out[j].StyleID })
	return out, nil
}

func roleKey(userID, roleID string) string   { return userID + "\x00" + roleID }
func styleKey(userID, styleID string) string { return userID + "\x00" + styleID }
func keyUser(key string) string {
	for i := 0; i < len(key); i++ {
		if key[i] == 0 {
			return key[:i]
		}
	}
	return key
}
