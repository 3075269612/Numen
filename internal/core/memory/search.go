package memory

// MemorySearchQuery filters memory retrieval.
type MemorySearchQuery struct {
	UserID          string
	RoleID          string
	Category        MemoryCategory
	Query           string
	IncludeArchived bool
	Limit           int
}

// MemorySearchResult is the retrieval response.
type MemorySearchResult struct {
	Entries []MemoryEntry `json:"entries"`
	Total   int           `json:"total"`
}

// KeywordSearchProvider is the always-available search capability.
type KeywordSearchProvider interface {
	Search(MemorySearchQuery) (MemorySearchResult, error)
}

// VectorSearchProvider is the optional semantic search capability.
type VectorSearchProvider interface {
	SearchSimilar(query MemorySearchQuery, embedding []float32, minSimilarity float64) ([]MemoryEntry, error)
}
