package memory

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrSemanticUnavailable marks a semantic service or index failure.
var ErrSemanticUnavailable = errors.New("semantic service unavailable")

// Default semantic recall and dedupe thresholds.
const (
	DefaultMinSimilarity        = 0.60
	DefaultNearThreshold        = 0.90
	DefaultTopK                 = 10
	DefaultCandidateLimit       = 50
	DefaultRerankCandidateLimit = 30
)

// SemanticConfig describes an OpenAI-compatible semantic service.
type SemanticConfig struct {
	Provider             string  `json:"provider"`
	BaseURL              string  `json:"baseURL"`
	EmbeddingModel       string  `json:"embeddingModel"`
	RerankModel          string  `json:"rerankModel,omitempty"`
	APIKey               string  `json:"apiKey,omitempty"`
	APIKeyEnv            string  `json:"apiKeyEnv,omitempty"`
	Timeout              string  `json:"timeout,omitempty"`
	MinSimilarity        float64 `json:"minSimilarity,omitempty"`
	NearThreshold        float64 `json:"nearThreshold,omitempty"`
	TopK                 int     `json:"topK,omitempty"`
	CandidateLimit       int     `json:"candidateLimit,omitempty"`
	RerankCandidateLimit int     `json:"rerankCandidateLimit,omitempty"`
}

// Normalize applies defaults and returns a validated config.
func (c SemanticConfig) Normalize() (SemanticConfig, error) {
	if strings.TrimSpace(c.Provider) == "" {
		c.Provider = "openai"
	}
	if strings.TrimSpace(c.BaseURL) == "" || strings.TrimSpace(c.EmbeddingModel) == "" {
		return c, fmt.Errorf("semantic config: baseURL and embeddingModel required")
	}
	if c.Provider != "openai" {
		return c, fmt.Errorf("semantic config: unsupported provider %q", c.Provider)
	}
	if c.Timeout == "" {
		c.Timeout = "30s"
	}
	if _, err := time.ParseDuration(c.Timeout); err != nil {
		return c, fmt.Errorf("semantic config: invalid timeout %q", c.Timeout)
	}
	if c.MinSimilarity == 0 {
		c.MinSimilarity = DefaultMinSimilarity
	}
	if c.NearThreshold == 0 {
		c.NearThreshold = DefaultNearThreshold
	}
	if c.NearThreshold < c.MinSimilarity || c.NearThreshold > 1 {
		return c, fmt.Errorf("semantic config: nearThreshold must be within [minSimilarity,1]")
	}
	if c.MinSimilarity < 0 || c.MinSimilarity > 1 {
		return c, fmt.Errorf("semantic config: minSimilarity must be within [0,1]")
	}
	if c.TopK == 0 {
		c.TopK = DefaultTopK
	}
	if c.CandidateLimit == 0 {
		c.CandidateLimit = DefaultCandidateLimit
	}
	if c.RerankCandidateLimit == 0 {
		c.RerankCandidateLimit = DefaultRerankCandidateLimit
	}
	return c, nil
}

// SemanticIndexEntry is one derived embedding in the local semantic index.
type SemanticIndexEntry struct {
	Entry     MemoryEntry `json:"entry"`
	Vector    []float32   `json:"vector"`
	Version   int         `json:"version"`
	UpdatedAt time.Time   `json:"updatedAt"`
}
