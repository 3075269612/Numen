package fusion

import (
	"context"
	"sort"
	"time"

	"numen/internal/core/memory"
	"numen/internal/core/run"
)

const rrfK = 60

// Search combines keyword and semantic recall with optional rerank.
type Search struct {
	Keyword              memory.MemoryStore
	Embedder             memory.EmbeddingProvider
	Index                memory.SemanticIndexStore
	Reranker             memory.RerankProvider
	Traces               run.TraceStore
	MinSimilarity        float64
	CandidateLimit       int
	TopK                 int
	RerankCandidateLimit int
	Now                  func() time.Time
}

func (s *Search) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Search) trace(action string, detail map[string]any) {
	if s.Traces == nil {
		return
	}
	_ = s.Traces.Append(run.Trace{
		TraceID: run.NewTraceID(), Kind: "memory", Action: action,
		Detail: detail, Timestamp: s.now(),
	})
}

func (s *Search) traceID(traceID, action string, detail map[string]any) {
	if s.Traces == nil {
		return
	}
	_ = s.Traces.Append(run.Trace{
		TraceID: traceID, Kind: "memory", Action: action,
		Detail: detail, Timestamp: s.now(),
	})
}

// Search performs hybrid memory recall.
func (s *Search) Search(ctx context.Context, query memory.MemorySearchQuery) (memory.MemorySearchResult, error) {
	queryTraceID := run.NewTraceID()
	kwQuery := query
	kwQuery.Limit = s.candidateLimit()
	kw, err := s.Keyword.Search(kwQuery)
	if err != nil {
		return memory.MemorySearchResult{}, err
	}
	s.traceID(queryTraceID, "memory_search", map[string]any{
		"queryTraceId": queryTraceID, "total": kw.Total, "candidateCount": len(kw.Entries),
	})
	if s.Embedder == nil || s.Index == nil {
		return keywordOnly(kw, queryTraceID), nil
	}
	if !s.Index.Has(query.UserID, query.RoleID, query.Category) {
		all, aerr := s.Keyword.Search(memory.MemorySearchQuery{
			UserID: query.UserID, RoleID: query.RoleID, Category: query.Category,
			IncludeArchived: false,
		})
		if aerr == nil && len(all.Entries) > 0 {
			_ = s.Index.Rebuild(ctx, all.Entries)
		}
	}
	allRes, aerr := s.Keyword.Search(memory.MemorySearchQuery{
		UserID: query.UserID, RoleID: query.RoleID, Category: query.Category,
		IncludeArchived: false,
	})
	if aerr != nil {
		s.trace(run.MemorySemanticFallback, map[string]any{
			"queryTraceId": queryTraceID, "fallbackReason": "candidate load failed",
		})
		return keywordOnly(kw, queryTraceID), nil
	}
	candidates := allRes.Entries
	if limit := s.candidateLimit(); len(candidates) > limit {
		candidates = candidates[:limit]
	}
	if len(candidates) == 0 {
		return keywordOnly(kw, queryTraceID), nil
	}
	texts := make([]string, 0, len(candidates)+1)
	texts = append(texts, query.Query)
	for _, e := range candidates {
		texts = append(texts, e.Content)
	}
	vectors, err := s.Embedder.Embed(ctx, texts)
	if err != nil || len(vectors) == 0 {
		s.trace(run.MemorySemanticFallback, map[string]any{
			"queryTraceId": queryTraceID, "fallbackReason": "embedding unavailable",
		})
		return keywordOnly(kw, queryTraceID), nil
	}
	sem := make([]memory.SemanticHit, 0, len(candidates))
	for i, e := range candidates {
		score := memory.CosineSimilarity(vectors[0], vectors[i+1])
		if score < s.minSimilarity() {
			continue
		}
		sem = append(sem, memory.SemanticHit{Entry: e, Score: score})
	}
	sort.Slice(sem, func(i, j int) bool { return sem[i].Score > sem[j].Score })
	topScore := 0.0
	if len(sem) > 0 {
		topScore = sem[0].Score
	}
	s.trace(run.MemorySemanticSearch, map[string]any{
		"queryTraceId": queryTraceID, "loadedCandidateCount": len(candidates), "candidateCount": len(sem),
		"minSimilarity": s.minSimilarity(), "topScore": topScore,
	})
	fused := s.fuse(kw.Entries, sem)
	s.trace(run.MemoryFusion, map[string]any{
		"queryTraceId": queryTraceID, "candidateCount": len(fused),
	})
	rerankLimit := s.rerankLimit()
	if s.Reranker != nil && rerankLimit > 0 {
		docs := make([]string, 0, min(rerankLimit, len(fused)))
		limited := fused
		if len(limited) > rerankLimit {
			limited = limited[:rerankLimit]
		}
		for _, h := range limited {
			docs = append(docs, h.Entry.Content)
		}
		scores, rerr := s.Reranker.Rerank(ctx, query.Query, docs, rerankLimit)
		if rerr != nil {
			s.trace(run.MemorySemanticFallback, map[string]any{
				"queryTraceId": queryTraceID, "fallbackReason": "rerank unavailable",
			})
		} else {
			reordered := make([]memory.MemorySearchHit, 0, len(limited))
			remaining := map[string]bool{}
			for _, h := range limited {
				remaining[h.Entry.MemoryID] = true
			}
			for _, sc := range scores {
				if sc.Index >= 0 && sc.Index < len(limited) {
					h := limited[sc.Index]
					h.Source = "rerank"
					h.Score = sc.Score
					reordered = append(reordered, h)
					delete(remaining, h.Entry.MemoryID)
				}
			}
			for _, h := range limited {
				if remaining[h.Entry.MemoryID] {
					reordered = append(reordered, h)
				}
			}
			fused = reordered
			s.trace(run.MemoryRerank, map[string]any{
				"queryTraceId": queryTraceID, "candidateCount": len(reordered),
			})
		}
	}
	limit := query.Limit
	if limit <= 0 {
		limit = s.topK()
	}
	if len(fused) > limit {
		fused = fused[:limit]
	}
	entries := make([]memory.MemoryEntry, 0, len(fused))
	for _, h := range fused {
		entries = append(entries, h.Entry)
	}
	return memory.MemorySearchResult{
		Entries: entries, Hits: fused, Total: len(entries), QueryTraceID: queryTraceID,
	}, nil
}

func (s *Search) fuse(keyword []memory.MemoryEntry, semantic []memory.SemanticHit) []memory.MemorySearchHit {
	byID := map[string]memory.MemoryEntry{}
	score := map[string]float64{}
	for i, e := range keyword {
		byID[e.MemoryID] = e
		score[e.MemoryID] += memory.RRFScore(i, rrfK)
	}
	for i, h := range semantic {
		byID[h.Entry.MemoryID] = h.Entry
		score[h.Entry.MemoryID] += memory.RRFScore(i, rrfK)
	}
	out := make([]memory.MemorySearchHit, 0, len(byID))
	for id, e := range byID {
		out = append(out, memory.MemorySearchHit{Entry: e, Score: score[id], Source: "fused"})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

func keywordOnly(kw memory.MemorySearchResult, queryTraceID string) memory.MemorySearchResult {
	hits := make([]memory.MemorySearchHit, 0, len(kw.Entries))
	for i, e := range kw.Entries {
		hits = append(hits, memory.MemorySearchHit{Entry: e, Score: memory.RRFScore(i, rrfK), Source: "keyword"})
	}
	return memory.MemorySearchResult{Entries: kw.Entries, Hits: hits, Total: kw.Total, QueryTraceID: queryTraceID}
}

func (s *Search) minSimilarity() float64 {
	if s.MinSimilarity > 0 {
		return s.MinSimilarity
	}
	return memory.DefaultMinSimilarity
}

func (s *Search) candidateLimit() int {
	if s.CandidateLimit > 0 {
		return s.CandidateLimit
	}
	return memory.DefaultCandidateLimit
}

func (s *Search) topK() int {
	if s.TopK > 0 {
		return s.TopK
	}
	return memory.DefaultTopK
}

func (s *Search) rerankLimit() int {
	if s.RerankCandidateLimit > 0 {
		return s.RerankCandidateLimit
	}
	return memory.DefaultRerankCandidateLimit
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
