package policy

import (
	"errors"
	"time"

	"numen/internal/core/memory"
	"numen/internal/core/run"
)

var ErrCategoryDenied = errors.New("memory category denied by policy")

// PolicyStore wraps a MemoryStore and enforces MemoryWritePolicy on writes.
type PolicyStore struct {
	Store  memory.MemoryStore
	Policy memory.MemoryWritePolicy
	Traces run.TraceStore
	Now    func() time.Time
}

func (s *PolicyStore) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *PolicyStore) Write(req memory.MemoryWriteRequest) (memory.MemoryWriteResult, error) {
	if s.Policy != nil && !s.Policy.Allowed(req.UserID, req.Category) {
		if s.Traces != nil {
			_ = s.Traces.Append(run.Trace{
				TraceID:   run.NewTraceID(),
				RunID:     req.SourceTraceID,
				SessionID: req.SourceSessionID,
				UserID:    req.UserID,
				RoleID:    req.RoleID,
				EventType: run.EventPermissionDenied,
				Kind:      "memory",
				Action:    "memory_category_denied",
				Detail: map[string]any{
					"category": string(req.Category),
					"reason":   "category banned by memory write policy",
				},
				Timestamp: s.now(),
			})
		}
		return memory.MemoryWriteResult{}, ErrCategoryDenied
	}
	return s.Store.Write(req)
}

func (s *PolicyStore) Update(req memory.MemoryUpdateRequest) (memory.MemoryEntry, error) {
	return s.Store.Update(req)
}

func (s *PolicyStore) Archive(userID, memoryID string) (memory.MemoryEntry, error) {
	return s.Store.Archive(userID, memoryID)
}

func (s *PolicyStore) Read(userID, memoryID string) (memory.MemoryEntry, error) {
	return s.Store.Read(userID, memoryID)
}

func (s *PolicyStore) Search(q memory.MemorySearchQuery) (memory.MemorySearchResult, error) {
	return s.Store.Search(q)
}
