package defaultcompress

import (
	"sort"
	"sync"

	corectx "numen/internal/core/context"
)

// MemoryCheckpointStore is a process-scoped checkpoint store.
type MemoryCheckpointStore struct {
	mu        sync.RWMutex
	byID      map[string]corectx.ContextCheckpoint
	bySession map[string][]string
}

// NewMemoryCheckpointStore creates an empty store.
func NewMemoryCheckpointStore() *MemoryCheckpointStore {
	return &MemoryCheckpointStore{
		byID:      map[string]corectx.ContextCheckpoint{},
		bySession: map[string][]string{},
	}
}

func (s *MemoryCheckpointStore) Save(c corectx.ContextCheckpoint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[c.CheckpointID] = c
	exists := false
	for _, id := range s.bySession[c.SessionID] {
		if id == c.CheckpointID {
			exists = true
			break
		}
	}
	if !exists {
		s.bySession[c.SessionID] = append(s.bySession[c.SessionID], c.CheckpointID)
	}
	return nil
}

func (s *MemoryCheckpointStore) Get(checkpointID string) (corectx.ContextCheckpoint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.byID[checkpointID]
	if !ok {
		return corectx.ContextCheckpoint{}, corectx.ErrNotFound
	}
	return c, nil
}

func (s *MemoryCheckpointStore) ListBySession(sessionID string) ([]corectx.ContextCheckpoint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []corectx.ContextCheckpoint
	for _, id := range s.bySession[sessionID] {
		if c, ok := s.byID[id]; ok {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}
