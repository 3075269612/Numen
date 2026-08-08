// Package local implements the local IM gateway store and service.
package local

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	coreim "numen/internal/core/im"
)

// ErrNotFound is returned when a binding or message is missing.
var ErrNotFound = errors.New("im record not found")

// Store implements core/im.BindingStore and core/im.MessageStore for both
// memory and file modes.
type Store struct {
	mu        sync.RWMutex
	root      string
	bindings  map[string]coreim.Binding
	messages  map[string][]coreim.Message
	codeIndex map[string]string
}

// New creates a memory store, or a file-backed store when dataDir is non-empty.
func New(dataDir string) *Store {
	s := &Store{
		root:      dataDir,
		bindings:  map[string]coreim.Binding{},
		messages:  map[string][]coreim.Message{},
		codeIndex: map[string]string{},
	}
	if dataDir != "" {
		s.load()
	}
	return s
}

func (s *Store) bindingsPath() string { return filepath.Join(s.root, "im", "bindings.json") }
func (s *Store) messagesPath() string { return filepath.Join(s.root, "im", "messages.json") }

func (s *Store) load() {
	_ = readJSON(s.bindingsPath(), &s.bindings)
	_ = readJSON(s.messagesPath(), &s.messages)
	for account, b := range s.bindings {
		if b.Code != "" {
			s.codeIndex[b.Code] = account
		}
	}
}

func (s *Store) persist() error {
	if s.root == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Join(s.root, "im"), 0o755); err != nil {
		return err
	}
	if err := writeJSON(s.bindingsPath(), s.bindings); err != nil {
		return err
	}
	return writeJSON(s.messagesPath(), s.messages)
}

// Create stores a new binding.
func (s *Store) Create(b coreim.Binding) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.bindings[b.AccountID]; ok {
		return errors.New("account already has a binding")
	}
	s.bindings[b.AccountID] = b
	if b.Code != "" {
		s.codeIndex[b.Code] = b.AccountID
	}
	return s.persist()
}

// GetByAccount returns the latest binding for an account.
func (s *Store) GetByAccount(accountID string) (coreim.Binding, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.bindings[accountID]
	if !ok {
		return coreim.Binding{}, ErrNotFound
	}
	return b, nil
}

// GetByCode resolves a binding by its QR code.
func (s *Store) GetByCode(code string) (coreim.Binding, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	accountID, ok := s.codeIndex[code]
	if !ok {
		return coreim.Binding{}, ErrNotFound
	}
	return s.bindings[accountID], nil
}

// ListByUser returns active bindings for a local user.
func (s *Store) ListByUser(userID string) ([]coreim.Binding, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]coreim.Binding, 0)
	for _, b := range s.bindings {
		if b.UserID == userID && b.Active {
			out = append(out, b)
		}
	}
	return out, nil
}

// Update replaces a binding and refreshes the code index.
func (s *Store) Update(b coreim.Binding) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.bindings[b.AccountID]; !ok {
		return ErrNotFound
	}
	old := s.bindings[b.AccountID]
	if old.Code != "" {
		delete(s.codeIndex, old.Code)
	}
	s.bindings[b.AccountID] = b
	if b.Code != "" {
		s.codeIndex[b.Code] = b.AccountID
	}
	return s.persist()
}

// Append stores one IM message.
func (s *Store) Append(m coreim.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m.MessageID == "" {
		m.MessageID = newID()
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now()
	}
	s.messages[m.AccountID] = append(s.messages[m.AccountID], m)
	return s.persist()
}

// ListByAccount returns the most recent messages for an account.
func (s *Store) ListByAccount(accountID string, limit int) ([]coreim.Message, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	all := s.messages[accountID]
	if limit <= 0 || limit > len(all) {
		limit = len(all)
	}
	if limit < 0 {
		limit = 0
	}
	out := make([]coreim.Message, 0, limit)
	start := len(all) - limit
	if start < 0 {
		start = 0
	}
	out = append(out, all[start:]...)
	return out, nil
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "msg_" + hex.EncodeToString(b)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return json.Unmarshal(b, v)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}
