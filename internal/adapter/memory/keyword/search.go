package keyword

import "numen/internal/core/memory"

// Search is a keyword search provider backed by a MemoryStore.
type Search struct {
	Store memory.MemoryStore
}

// Search delegates to the store's built-in keyword search.
func (s *Search) Search(query memory.MemorySearchQuery) (memory.MemorySearchResult, error) {
	if s.Store == nil {
		return memory.MemorySearchResult{}, memory.ErrNotFound
	}
	return s.Store.Search(query)
}
