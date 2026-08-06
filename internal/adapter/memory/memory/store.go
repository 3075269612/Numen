package memory

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"numen/internal/core/memory"
	"numen/internal/core/run"
)

// Store is a process-scoped memory store.
type Store struct {
	mu      sync.RWMutex
	entries map[string][]memory.MemoryEntry
	Traces  run.TraceStore
	Now     func() time.Time
}

// New creates an empty in-memory store.
func New() *Store {
	return &Store{entries: map[string][]memory.MemoryEntry{}}
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Store) trace(action string, detail map[string]any) {
	if s.Traces == nil {
		return
	}
	_ = s.Traces.Append(run.Trace{
		TraceID: run.NewTraceID(), Kind: "memory", Action: action,
		Detail: detail, Timestamp: s.now(),
	})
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
	now := s.now()
	for _, e := range s.entries[key] {
		if e.Archived || strings.TrimSpace(e.Content) != strings.TrimSpace(req.Content) {
			continue
		}
		updated := e
		updated.Sources = append(updated.Sources, memory.MemorySource{
			SessionID: req.SourceSessionID, MessageID: req.SourceMessageID,
			TraceID: req.SourceTraceID, RecordedAt: now,
		})
		updated.Confidence = bumpConfidence(e.Confidence)
		updated.UpdatedAt = now
		s.replaceEntry(key, e.MemoryID, updated)
		s.trace(run.MemoryWriteDuplicate, map[string]any{
			"memoryId": e.MemoryID, "userId": req.UserID, "roleId": req.RoleID,
			"category": string(req.Category), "confidence": updated.Confidence,
		})
		return memory.MemoryWriteResult{
			MemoryID: e.MemoryID, Success: true, DuplicateOf: e.MemoryID,
			Outcome: memory.OutcomeDuplicate, Similarity: 1, Confidence: updated.Confidence,
		}, nil
	}
	source := memory.MemorySource{
		SessionID: req.SourceSessionID, MessageID: req.SourceMessageID,
		TraceID: req.SourceTraceID, RecordedAt: now,
	}
	entry := memory.MemoryEntry{
		MemoryID:        fmt.Sprintf("mem-%d-%d", now.UnixNano(), len(s.entries[key])),
		UserID:          req.UserID,
		RoleID:          req.RoleID,
		Category:        req.Category,
		Scope:           memory.ScopeRole,
		Content:         strings.TrimSpace(req.Content),
		SourceSessionID: req.SourceSessionID,
		SourceMessageID: req.SourceMessageID,
		SourceTraceID:   req.SourceTraceID,
		Sources:         []memory.MemorySource{source},
		Confidence:      req.Confidence,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	s.entries[key] = append(s.entries[key], entry)
	s.trace(run.MemoryWriteCreated, map[string]any{
		"memoryId": entry.MemoryID, "userId": req.UserID, "roleId": req.RoleID,
		"category": string(req.Category), "confidence": entry.Confidence,
	})
	return memory.MemoryWriteResult{
		MemoryID: entry.MemoryID, Success: true, Outcome: memory.OutcomeCreated,
		Confidence: entry.Confidence,
	}, nil
}

func (s *Store) Update(req memory.MemoryUpdateRequest) (memory.MemoryEntry, error) {
	if req.UserID == "" || req.MemoryID == "" {
		return memory.MemoryEntry{}, fmt.Errorf("userId and memoryId required")
	}
	if req.Source.TraceID == "" {
		return memory.MemoryEntry{}, fmt.Errorf("source trace required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, entries := range s.entries {
		if !strings.HasPrefix(k, req.UserID+":") {
			continue
		}
		for i := range entries {
			if entries[i].MemoryID != req.MemoryID {
				continue
			}
			now := s.now()
			if req.Content != "" {
				entries[i].Content = strings.TrimSpace(req.Content)
			}
			if req.Confidence > 0 {
				entries[i].Confidence = req.Confidence
			} else if entries[i].Confidence == 0 {
				entries[i].Confidence = 80
			}
			entries[i].Sources = append(entries[i].Sources, req.Source)
			entries[i].UpdatedAt = now
			s.entries[k] = entries
			s.trace(run.MemoryWriteUpdated, map[string]any{
				"memoryId": entries[i].MemoryID, "userId": req.UserID, "roleId": entries[i].RoleID,
				"category": string(entries[i].Category), "confidence": entries[i].Confidence,
			})
			return entries[i], nil
		}
	}
	return memory.MemoryEntry{}, memory.ErrNotFound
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

func (s *Store) replaceEntry(key, memoryID string, updated memory.MemoryEntry) {
	entries := s.entries[key]
	for i := range entries {
		if entries[i].MemoryID == memoryID {
			entries[i] = updated
			s.entries[key] = entries
			return
		}
	}
}

func bumpConfidence(current int) int {
	if current >= 100 {
		return 100
	}
	if current+5 > 100 {
		return 100
	}
	return current + 5
}
