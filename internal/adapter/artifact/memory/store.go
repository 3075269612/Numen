package memory

import (
	"errors"
	"sync"

	"numen/internal/core/artifact"
)

// Store keeps tool artifacts in memory.
type Store struct {
	mu       sync.RWMutex
	byID     map[string]artifact.ToolArtifact
	byCallID map[string]string
}

func NewStore() *Store {
	return &Store{
		byID:     map[string]artifact.ToolArtifact{},
		byCallID: map[string]string{},
	}
}

func (s *Store) Create(a artifact.ToolArtifact) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[a.ArtifactID] = a
	s.byCallID[a.CallID] = a.ArtifactID
	return nil
}

func (s *Store) Get(id string) (artifact.ToolArtifact, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.byID[id]
	if !ok {
		return artifact.ToolArtifact{}, ErrNotFound
	}
	return a, nil
}

func (s *Store) FindByCall(callID string) (artifact.ToolArtifact, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.byCallID[callID]
	if !ok {
		return artifact.ToolArtifact{}, ErrNotFound
	}
	return s.byID[id], nil
}

var ErrNotFound = errors.New("record not found")
