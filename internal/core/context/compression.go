package context

import (
	"context"
	"fmt"
	"time"

	"numen/internal/core/memory"
)

// CompressionPolicy controls when and how context compression runs.
type CompressionPolicy struct {
	HighWatermark        float64
	LowWatermark         float64
	MaxContextTokens     int
	ProtectFirstMessages int
	ProtectRecentRounds  int
}

// DefaultCompressionPolicy matches the spec assumptions.
func DefaultCompressionPolicy() CompressionPolicy {
	return CompressionPolicy{
		HighWatermark:        0.75,
		LowWatermark:         0.40,
		MaxContextTokens:     128000,
		ProtectFirstMessages: 2,
		ProtectRecentRounds:  4,
	}
}

// Validate checks policy invariants.
func (p CompressionPolicy) Validate() error {
	if p.HighWatermark <= p.LowWatermark {
		return fmt.Errorf("high watermark must be greater than low watermark")
	}
	if p.MaxContextTokens <= 0 {
		return fmt.Errorf("max context tokens must be positive")
	}
	if p.ProtectFirstMessages < 0 || p.ProtectRecentRounds < 0 {
		return fmt.Errorf("protect counts cannot be negative")
	}
	return nil
}

// ContextCheckpoint is an immutable summary created by compression.
type ContextCheckpoint struct {
	CheckpointID          string    `json:"checkpointId"`
	SessionID             string    `json:"sessionId"`
	SummaryText           string    `json:"summaryText"`
	FirstRemovedMessageID string    `json:"firstRemovedMessageId,omitempty"`
	LastRemovedMessageID  string    `json:"lastRemovedMessageId,omitempty"`
	CreatedAt             time.Time `json:"createdAt"`
	FilePath              string    `json:"filePath,omitempty"`
}

// ContextCheckpointStore persists compression checkpoints.
type ContextCheckpointStore interface {
	Save(ContextCheckpoint) error
	Get(checkpointID string) (ContextCheckpoint, error)
	ListBySession(sessionID string) ([]ContextCheckpoint, error)
}

// CompressionResult is returned by a compressor.
type CompressionResult struct {
	Compressed       bool
	Checkpoint       *ContextCheckpoint
	MemoryWrites     []memory.MemoryWriteRequest
	ContextMessages  []Message
	RetainedEstimate int
}

// ContextCompressor builds bounded context views without rewriting raw history.
type ContextCompressor interface {
	ShouldCompress(usage UsageInfo, policy CompressionPolicy) bool
	Compress(
		ctx context.Context,
		history []Message,
		sessionID string,
		userID string,
		roleID string,
		policy CompressionPolicy,
		client ModelClient,
		writer memory.SerializedMemoryWriter,
		checkpoints ContextCheckpointStore,
	) (CompressionResult, error)
}
