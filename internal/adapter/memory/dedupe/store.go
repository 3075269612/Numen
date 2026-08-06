package dedupe

import (
	"context"
	"strings"
	"time"

	"numen/internal/core/memory"
	"numen/internal/core/run"
)

// Store wraps a MemoryStore with semantic dedupe and index synchronization.
type Store struct {
	Store          memory.MemoryStore
	Embedder       memory.EmbeddingProvider
	Index          memory.SemanticIndexStore
	Traces         run.TraceStore
	NearThreshold  float64
	CandidateLimit int
	Now            func() time.Time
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
	if s.Embedder == nil || s.Index == nil {
		return s.Store.Write(req)
	}
	ctx := context.Background()
	all, serr := s.Store.Search(memory.MemorySearchQuery{
		UserID: req.UserID, RoleID: req.RoleID, Category: req.Category,
		IncludeArchived: false,
	})
	if serr != nil {
		s.trace(run.MemoryDedupeFallback, map[string]any{
			"userId": req.UserID, "roleId": req.RoleID, "category": string(req.Category),
			"fallbackReason": "candidate load failed",
		})
		return s.Store.Write(req)
	}
	candidates := all.Entries
	if limit := s.candidateLimit(); len(candidates) > limit {
		candidates = candidates[:limit]
	}
	if len(candidates) == 0 {
		return s.Store.Write(req)
	}
	texts := make([]string, 0, len(candidates)+1)
	texts = append(texts, req.Content)
	for _, e := range candidates {
		texts = append(texts, e.Content)
	}
	vectors, err := s.Embedder.Embed(ctx, texts)
	if err != nil || len(vectors) == 0 {
		s.trace(run.MemoryDedupeFallback, map[string]any{
			"userId": req.UserID, "roleId": req.RoleID, "category": string(req.Category),
			"fallbackReason": "embedding unavailable",
		})
		return s.Store.Write(req)
	}
	best := -1
	bestScore := 0.0
	for i := range candidates {
		score := memory.CosineSimilarity(vectors[0], vectors[i+1])
		if score > bestScore {
			bestScore = score
			best = i
		}
	}
	if best >= 0 && bestScore >= s.nearThreshold() {
		cand := candidates[best]
		update := memory.MemoryUpdateRequest{
			MemoryID: cand.MemoryID, UserID: req.UserID,
			Source: memory.MemorySource{
				SessionID: req.SourceSessionID, MessageID: req.SourceMessageID,
				TraceID: req.SourceTraceID, RecordedAt: s.now(),
			},
			Confidence: bumpConfidence(cand.Confidence),
		}
		if sameText(cand.Content, req.Content) {
			update.Content = cand.Content
		} else {
			update.Content = req.Content
		}
		updated, uerr := s.Store.Update(update)
		if uerr != nil {
			return memory.MemoryWriteResult{}, uerr
		}
		_ = s.Index.Upsert(ctx, updated)
		s.trace(run.MemoryDedupe, map[string]any{
			"userId": req.UserID, "roleId": req.RoleID, "category": string(req.Category),
			"memoryId": updated.MemoryID, "mode": "near", "similarity": bestScore,
		})
		outcome := memory.OutcomeUpdated
		if sameText(cand.Content, req.Content) {
			outcome = memory.OutcomeDuplicate
		}
		return memory.MemoryWriteResult{
			MemoryID: updated.MemoryID, Success: true, DuplicateOf: updated.MemoryID,
			Outcome: outcome, Similarity: bestScore, Confidence: updated.Confidence,
		}, nil
	}
	res, werr := s.Store.Write(req)
	if werr != nil || !res.Success {
		return res, werr
	}
	if entry, rerr := s.Store.Read(req.UserID, res.MemoryID); rerr == nil {
		_ = s.Index.Upsert(ctx, entry)
	}
	return res, nil
}

func (s *Store) Update(req memory.MemoryUpdateRequest) (memory.MemoryEntry, error) {
	entry, err := s.Store.Update(req)
	if err == nil && s.Index != nil {
		_ = s.Index.Upsert(context.Background(), entry)
	}
	return entry, err
}

func (s *Store) Archive(userID, memoryID string) (memory.MemoryEntry, error) {
	entry, err := s.Store.Archive(userID, memoryID)
	if err == nil && s.Index != nil {
		_ = s.Index.Upsert(context.Background(), entry)
	}
	return entry, err
}

func (s *Store) Read(userID, memoryID string) (memory.MemoryEntry, error) {
	return s.Store.Read(userID, memoryID)
}

func (s *Store) Search(query memory.MemorySearchQuery) (memory.MemorySearchResult, error) {
	return s.Store.Search(query)
}

func (s *Store) nearThreshold() float64 {
	if s.NearThreshold > 0 {
		return s.NearThreshold
	}
	return memory.DefaultNearThreshold
}

func (s *Store) candidateLimit() int {
	if s.CandidateLimit > 0 {
		return s.CandidateLimit
	}
	return memory.DefaultCandidateLimit
}

func sameText(a, b string) bool {
	return strings.TrimSpace(a) == strings.TrimSpace(b)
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
