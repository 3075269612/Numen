package fusion

import (
	"context"
	"strings"
	"testing"

	memmemory "numen/internal/adapter/memory/memory"
	semanticindex "numen/internal/adapter/semantic/index"
	storemem "numen/internal/adapter/store/memory"
	"numen/internal/core/memory"
	"numen/internal/core/run"
)

type fakeEmbedder struct{}

func (fakeEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, 0, len(texts))
	for _, text := range texts {
		if strings.Contains(strings.ToLower(text), "short") {
			out = append(out, []float32{1, 0})
		} else {
			out = append(out, []float32{0, 1})
		}
	}
	return out, nil
}

type failingReranker struct{}

func (failingReranker) Rerank(context.Context, string, []string, int) ([]memory.RerankScore, error) {
	return nil, memory.ErrSemanticUnavailable
}

func newKeywordStore(t *testing.T) memory.MemoryStore {
	t.Helper()
	s := memmemory.New()
	for _, c := range []string{"user prefers short answers", "user likes tea"} {
		if _, err := s.Write(memory.MemoryWriteRequest{
			UserID: "u1", RoleID: "r1", Category: memory.CategoryPreference,
			Content: c, SourceTraceID: run.NewTraceID(), Confidence: 80,
		}); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestSearchFusesSemanticAndKeyword(t *testing.T) {
	kw := newKeywordStore(t)
	idx := semanticindex.NewMemory()
	idx.Embedder = fakeEmbedder{}
	s := &Search{Keyword: kw, Embedder: fakeEmbedder{}, Index: idx, TopK: 5}
	res, err := s.Search(context.Background(), memory.MemorySearchQuery{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryPreference, Query: "short answers",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) == 0 || res.Entries[0].Content != "user prefers short answers" {
		t.Fatalf("semantic target not ranked first: %+v", res.Entries)
	}
	if len(res.Hits) == 0 || res.Hits[0].Source != "fused" {
		t.Fatalf("expected fused hits, got %+v", res.Hits)
	}
}

func TestEmbeddingFailureFallsBackToKeyword(t *testing.T) {
	kw := newKeywordStore(t)
	traces := storemem.NewTraceStore()
	s := &Search{
		Keyword: kw,
		Embedder: embeddingFunc(func(context.Context, []string) ([][]float32, error) {
			return nil, memory.ErrSemanticUnavailable
		}),
		Index:  semanticindex.NewMemory(),
		Traces: traces,
		TopK:   5,
	}
	res, err := s.Search(context.Background(), memory.MemorySearchQuery{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryPreference, Query: "short answers",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total == 0 {
		t.Fatal("keyword fallback returned no results")
	}
	all, _ := traces.ListByRun("")
	found := false
	for _, tr := range all {
		if tr.Action == "memory_semantic_fallback" {
			found = true
		}
	}
	if !found {
		t.Fatalf("fallback trace missing: %+v", all)
	}
}

func TestRerankFailureFallsBackToFused(t *testing.T) {
	kw := newKeywordStore(t)
	idx := semanticindex.NewMemory()
	idx.Embedder = fakeEmbedder{}
	traces := storemem.NewTraceStore()
	s := &Search{
		Keyword: kw, Embedder: fakeEmbedder{}, Index: idx, Reranker: failingReranker{},
		Traces: traces, TopK: 5,
	}
	res, err := s.Search(context.Background(), memory.MemorySearchQuery{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryPreference, Query: "short answers",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total == 0 {
		t.Fatal("fused fallback returned no results")
	}
	all, _ := traces.ListByRun("")
	found := false
	for _, tr := range all {
		if tr.Action == "memory_semantic_fallback" {
			found = true
		}
	}
	if !found {
		t.Fatalf("rerank fallback trace missing: %+v", all)
	}
}

type embeddingFunc func(context.Context, []string) ([][]float32, error)

func (f embeddingFunc) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	return f(ctx, texts)
}
