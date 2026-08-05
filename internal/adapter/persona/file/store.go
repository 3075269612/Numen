package file

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"numen/internal/core/persona"
)

// Store persists role cards and style entries as user-scoped JSON files.
type Store struct {
	root string
	mu   sync.RWMutex
}

func New(root string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(root, "roles"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(root, "styles"), 0o755); err != nil {
		return nil, err
	}
	return &Store{root: root}, nil
}

func (s *Store) SaveRoleCard(card persona.RoleCard) error {
	return s.saveFile("roles", card.UserID, card.RoleID, card)
}

func (s *Store) GetRoleCard(userID, roleID string) (persona.RoleCard, error) {
	var card persona.RoleCard
	if err := s.loadFile("roles", userID, roleID, &card); err != nil {
		return persona.RoleCard{}, err
	}
	return card, nil
}

func (s *Store) ListRoleCards(userID string) ([]persona.RoleCard, error) {
	return s.listRoleCards(userID)
}

func (s *Store) SaveStyleEntry(style persona.StyleEntry) error {
	return s.saveFile("styles", style.UserID, style.StyleID, style)
}

func (s *Store) GetStyleEntry(userID, styleID string) (persona.StyleEntry, error) {
	var style persona.StyleEntry
	if err := s.loadFile("styles", userID, styleID, &style); err != nil {
		return persona.StyleEntry{}, err
	}
	return style, nil
}

func (s *Store) ListStyleEntries(userID string) ([]persona.StyleEntry, error) {
	return s.listStyleEntries(userID)
}

func (s *Store) saveFile(kind, userID, id string, v any) error {
	if !persona.ValidID(userID) || !persona.ValidID(id) {
		return persona.ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.root, kind, userID, id+".json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func (s *Store) loadFile(kind, userID, id string, v any) error {
	if !persona.ValidID(userID) || !persona.ValidID(id) {
		return persona.ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, err := os.ReadFile(filepath.Join(s.root, kind, userID, id+".json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return persona.ErrNotFound
		}
		return err
	}
	return json.Unmarshal(data, v)
}

func (s *Store) listRoleCards(userID string) ([]persona.RoleCard, error) {
	if !persona.ValidID(userID) {
		return nil, persona.ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	dir := filepath.Join(s.root, "roles", userID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []persona.RoleCard{}, nil
		}
		return nil, err
	}
	out := make([]persona.RoleCard, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		var v persona.RoleCard
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].RoleID < out[j].RoleID
	})
	return out, nil
}

func (s *Store) listStyleEntries(userID string) ([]persona.StyleEntry, error) {
	if !persona.ValidID(userID) {
		return nil, persona.ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	dir := filepath.Join(s.root, "styles", userID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []persona.StyleEntry{}, nil
		}
		return nil, err
	}
	out := make([]persona.StyleEntry, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		var v persona.StyleEntry
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].StyleID < out[j].StyleID
	})
	return out, nil
}
