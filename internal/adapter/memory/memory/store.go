package memory

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"numen/internal/core/memory"
)

// Store is a process-scoped memory store.
type Store struct {
	mu      sync.RWMutex
	entries map[string][]memory.MemoryEntry
}

// New creates an empty in-memory store.
func New() *Store {
	return &Store{entries: map[string][]memory.MemoryEntry{}}
}

func (s *Store) Write(req memory.MemoryWriteRequest) (memory.MemoryWriteResult, error) {
	if err := req.Validate(); err != nil {
		return memory.MemoryWriteResult{}, err
	}
	if err := memory.ValidateScopeIDs(req.UserID, req.RoleID, req.Category); err != nil {
		return memory.MemoryWriteResult{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := key(req.UserID, req.RoleID, req.Category)
	for _, e := range s.entries[key] {
		if !e.Archived && strings.TrimSpace(e.Content) == strings.TrimSpace(req.Content) {
			return memory.MemoryWriteResult{MemoryID: e.MemoryID, Success: true, DuplicateOf: e.MemoryID}, nil
		}
	}
	entry := memory.MemoryEntry{
		MemoryID:        fmt.Sprintf("mem-%d-%d", time.Now().UnixNano(), len(s.entries[key])),
		UserID:          req.UserID,
		RoleID:          req.RoleID,
		Category:        req.Category,
		Scope:           memory.ScopeRole,
		Content:         strings.TrimSpace(req.Content),
		SourceSessionID: req.SourceSessionID,
		SourceMessageID: req.SourceMessageID,
		SourceTraceID:   req.SourceTraceID,
		Confidence:      req.Confidence,
		CreatedAt:       time.Now(),
	}
	s.entries[key] = append(s.entries[key], entry)
	return memory.MemoryWriteResult{MemoryID: entry.MemoryID, Success: true}, nil
}

func (s *Store) Archive(userID, memoryID string) (memory.MemoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, entries := range s.entries {
		if !strings.HasPrefix(k, userID+":") {
			continue
		}
		for i := range entries {
			if entries[i].MemoryID == memoryID {
				entries[i].Archived = true
				s.entries[k] = entries
				return entries[i], nil
			}
		}
	}
	return memory.MemoryEntry{}, memory.ErrNotFound
}

func (s *Store) Read(userID, memoryID string) (memory.MemoryEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for k, entries := range s.entries {
		if !strings.HasPrefix(k, userID+":") {
			continue
		}
		for _, e := range entries {
			if e.MemoryID == memoryID {
				return e, nil
			}
		}
	}
	return memory.MemoryEntry{}, memory.ErrNotFound
}

func (s *Store) Search(query memory.MemorySearchQuery) (memory.MemorySearchResult, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []memory.MemoryEntry
	for k, entries := range s.entries {
		if !strings.HasPrefix(k, query.UserID+":"+query.RoleID+":") {
			continue
		}
		for _, e := range entries {
			if query.Category != "" && e.Category != query.Category {
				continue
			}
			if !query.IncludeArchived && e.Archived {
				continue
			}
			if query.Query != "" && !strings.Contains(strings.ToLower(e.Content), strings.ToLower(query.Query)) {
				continue
			}
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	if query.Limit > 0 && len(out) > query.Limit {
		out = out[:query.Limit]
	}
	return memory.MemorySearchResult{Entries: out, Total: len(out)}, nil
}

func key(userID, roleID string, category memory.MemoryCategory) string {
	return userID + ":" + roleID + ":" + string(category)
}
