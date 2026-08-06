package dedupe

import (
	"context"
	"strings"
	"testing"

	memmemory "numen/internal/adapter/memory/memory"
	semanticindex "numen/internal/adapter/semantic/index"
	storemem "numen/internal/adapter/store/memory"
	"numen/internal/core/memory"
)

type fakeEmbedder struct{}

func (fakeEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, 0, len(texts))
	for _, text := range texts {
		if strings.Contains(strings.ToLower(text), "short") || strings.Contains(strings.ToLower(text), "concise") {
			out = append(out, []float32{1, 0})
		} else {
			out = append(out, []float32{0, 1})
		}
	}
	return out, nil
}

func newStore() (*Store, memory.MemoryStore) {
	base := memmemory.New()
	idx := semanticindex.NewMemory()
	idx.Embedder = fakeEmbedder{}
	return &Store{
		Store: base, Embedder: fakeEmbedder{}, Index: idx,
		NearThreshold: 0.8,
	}, base
}

func TestNearDuplicateUpdatesExistingFact(t *testing.T) {
	s, _ := newStore()
	first, err := s.Write(memory.MemoryWriteRequest{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryPreference,
		Content: "user prefers short answers", SourceTraceID: "t1", Confidence: 80,
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Write(memory.MemoryWriteRequest{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryPreference,
		Content: "user likes concise replies", SourceSessionID: "s2",
		SourceTraceID: "t2", Confidence: 80,
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.Outcome != memory.OutcomeUpdated || second.MemoryID != first.MemoryID {
		t.Fatalf("expected updated same id, got %+v first=%s", second, first.MemoryID)
	}
	if second.Confidence != 85 {
		t.Fatalf("expected confidence 85, got %d", second.Confidence)
	}
	entry, err := s.Read("u1", first.MemoryID)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Content != "user likes concise replies" || len(entry.Sources) != 2 {
		t.Fatalf("entry not updated correctly: %+v", entry)
	}
}

func TestExactDuplicateDoesNotCreateNewCard(t *testing.T) {
	s, _ := newStore()
	req := memory.MemoryWriteRequest{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryPreference,
		Content: "user prefers short answers", SourceTraceID: "t1", Confidence: 80,
	}
	first, err := s.Write(req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Write(req)
	if err != nil {
		t.Fatal(err)
	}
	if second.Outcome != memory.OutcomeDuplicate || second.MemoryID != first.MemoryID {
		t.Fatalf("expected duplicate same id, got %+v", second)
	}
}

func TestNewFactCreatesNewCard(t *testing.T) {
	s, _ := newStore()
	first, _ := s.Write(memory.MemoryWriteRequest{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryPreference,
		Content: "user prefers short answers", SourceTraceID: "t1", Confidence: 80,
	})
	second, err := s.Write(memory.MemoryWriteRequest{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryPreference,
		Content: "user likes tea", SourceTraceID: "t2", Confidence: 80,
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.Outcome != memory.OutcomeCreated || second.MemoryID == first.MemoryID {
		t.Fatalf("expected new card, got %+v", second)
	}
}

func TestEmbeddingFailureFallsBackToExact(t *testing.T) {
	base := memmemory.New()
	traces := storemem.NewTraceStore()
	s := &Store{
		Store: base,
		Embedder: embeddingFunc(func(context.Context, []string) ([][]float32, error) {
			return nil, memory.ErrSemanticUnavailable
		}),
		Index:  semanticindex.NewMemory(),
		Traces: traces,
	}
	req := memory.MemoryWriteRequest{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryPreference,
		Content: "user prefers short answers", SourceTraceID: "t1", Confidence: 80,
	}
	if _, err := s.Write(req); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write(req); err != nil {
		t.Fatal(err)
	}
	res, _ := s.Search(memory.MemorySearchQuery{UserID: "u1", RoleID: "r1", Query: "short"})
	if res.Total != 1 {
		t.Fatalf("fallback exact dedupe created duplicates: %+v", res.Entries)
	}
	all, _ := traces.ListByRun("")
	found := false
	for _, tr := range all {
		if tr.Action == "memory_dedupe_fallback" {
			found = true
		}
	}
	if !found {
		t.Fatalf("dedupe fallback trace missing: %+v", all)
	}
}

func TestArchivedEntryIsNotDedupeCandidate(t *testing.T) {
	s, _ := newStore()
	first, err := s.Write(memory.MemoryWriteRequest{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryPreference,
		Content: "user prefers short answers", SourceTraceID: "t1", Confidence: 80,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Archive("u1", first.MemoryID); err != nil {
		t.Fatal(err)
	}
	second, err := s.Write(memory.MemoryWriteRequest{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryPreference,
		Content: "user likes concise replies", SourceTraceID: "t2", Confidence: 80,
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.Outcome != memory.OutcomeCreated || second.MemoryID == first.MemoryID {
		t.Fatalf("archived entry was reused as dedupe candidate: %+v", second)
	}
}

type embeddingFunc func(context.Context, []string) ([][]float32, error)

func (f embeddingFunc) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	return f(ctx, texts)
}
