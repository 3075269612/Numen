package memory

import "context"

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
	Entries      []MemoryEntry     `json:"entries"`
	Hits         []MemorySearchHit `json:"hits,omitempty"`
	Total        int               `json:"total"`
	QueryTraceID string            `json:"queryTraceId,omitempty"`
}

// MemorySearchHit is one ranked retrieval result.
type MemorySearchHit struct {
	Entry  MemoryEntry `json:"entry"`
	Score  float64     `json:"score"`
	Source string      `json:"source"`
}

// KeywordSearchProvider is the always-available search capability.
type KeywordSearchProvider interface {
	Search(MemorySearchQuery) (MemorySearchResult, error)
}

// VectorSearchProvider is the optional semantic search capability.
type VectorSearchProvider interface {
	SearchSimilar(query MemorySearchQuery, embedding []float32, minSimilarity float64) ([]MemoryEntry, error)
}

// EmbeddingProvider produces vector embeddings for text.
type EmbeddingProvider interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// RerankScore is one rerank result.
type RerankScore struct {
	Index int
	Score float64
}

// RerankProvider reorders candidate documents relative to a query.
type RerankProvider interface {
	Rerank(ctx context.Context, query string, documents []string, topN int) ([]RerankScore, error)
}

// SemanticIndexStore persists and queries derived memory embeddings.
type SemanticIndexStore interface {
	Has(userID, roleID string, category MemoryCategory) bool
	Rebuild(ctx context.Context, entries []MemoryEntry) error
	SearchSimilar(ctx context.Context, query MemorySearchQuery, embedding []float32, minSimilarity float64, limit int) ([]SemanticHit, error)
	Upsert(ctx context.Context, entry MemoryEntry) error
}

// SemanticHit is one semantic search result with its similarity score.
type SemanticHit struct {
	Entry MemoryEntry
	Score float64
}

// HybridSearch combines keyword and semantic recall.
type HybridSearch interface {
	Search(ctx context.Context, query MemorySearchQuery) (MemorySearchResult, error)
}
