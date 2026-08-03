package memory

import (
	"sort"
	"sync"

	corectx "numen/internal/core/context"
)

// Store is the process-scoped session store.
type Store struct {
	mu       sync.RWMutex
	sessions map[string]corectx.Session
	messages map[string][]corectx.Message
}

// New creates an empty in-memory session store.
func New() *Store {
	return &Store{
		sessions: map[string]corectx.Session{},
		messages: map[string][]corectx.Message{},
	}
}

func (s *Store) Create(session corectx.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sessions[session.SessionID]; ok {
		return corectx.ErrNotFound
	}
	s.sessions[session.SessionID] = session
	s.messages[session.SessionID] = []corectx.Message{}
	return nil
}

func (s *Store) Get(sessionID string) (corectx.Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	session, ok := s.sessions[sessionID]
	if !ok {
		return corectx.Session{}, corectx.ErrNotFound
	}
	return session, nil
}

func (s *Store) AppendMessage(sessionID string, m corectx.Message) error {
	if err := corectx.ValidateMessage(m); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[sessionID]
	if !ok {
		return corectx.ErrNotFound
	}
	session.MessageCount++
	if m.CreatedAt.After(session.LastMessageAt) {
		session.LastMessageAt = m.CreatedAt
	}
	s.sessions[sessionID] = session
	s.messages[sessionID] = append(s.messages[sessionID], m)
	return nil
}

func (s *Store) LoadMessages(sessionID string) ([]corectx.Message, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.sessions[sessionID]; !ok {
		return nil, corectx.ErrNotFound
	}
	out := append([]corectx.Message(nil), s.messages[sessionID]...)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}
