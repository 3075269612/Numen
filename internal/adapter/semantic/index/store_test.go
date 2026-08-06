package index

import (
	"context"
	"strings"
	"testing"

	"numen/internal/core/memory"
)

type fakeEmbedder struct{}

func (fakeEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, 0, len(texts))
	for _, text := range texts {
		if strings.Contains(strings.ToLower(text), "alpha") {
			out = append(out, []float32{1, 0})
		} else {
			out = append(out, []float32{0, 1})
		}
	}
	return out, nil
}

func TestRebuildSearchAndUpsert(t *testing.T) {
	idx := NewMemory()
	idx.Embedder = fakeEmbedder{}
	entries := []memory.MemoryEntry{
		{MemoryID: "m1", UserID: "u1", RoleID: "r1", Category: memory.CategoryEvent, Content: "alpha"},
		{MemoryID: "m2", UserID: "u1", RoleID: "r1", Category: memory.CategoryEvent, Content: "beta"},
	}
	if err := idx.Rebuild(context.Background(), entries); err != nil {
		t.Fatal(err)
	}
	hits, err := idx.SearchSimilar(context.Background(), memory.MemorySearchQuery{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryEvent,
	}, []float32{1, 0}, 0.5, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Entry.MemoryID != "m1" {
		t.Fatalf("expected only m1, got %+v", hits)
	}

	updated := memory.MemoryEntry{MemoryID: "m3", UserID: "u1", RoleID: "r1", Category: memory.CategoryEvent, Content: "gamma"}
	if err := idx.Upsert(context.Background(), updated); err != nil {
		t.Fatal(err)
	}
	hits, err = idx.SearchSimilar(context.Background(), memory.MemorySearchQuery{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryEvent,
	}, []float32{0, 1}, 0.5, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 2 {
		t.Fatalf("expected two hits, got %+v", hits)
	}
}

func TestSearchExcludesArchived(t *testing.T) {
	idx := NewMemory()
	idx.Embedder = fakeEmbedder{}
	archived := memory.MemoryEntry{MemoryID: "m1", UserID: "u1", RoleID: "r1", Category: memory.CategoryEvent, Content: "old", Archived: true}
	active := memory.MemoryEntry{MemoryID: "m2", UserID: "u1", RoleID: "r1", Category: memory.CategoryEvent, Content: "new"}
	_ = idx.Rebuild(context.Background(), []memory.MemoryEntry{archived, active})
	hits, _ := idx.SearchSimilar(context.Background(), memory.MemorySearchQuery{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryEvent,
	}, []float32{1, 0}, 0, 10)
	for _, h := range hits {
		if h.Entry.Archived {
			t.Fatalf("archived entry returned: %+v", h)
		}
	}
}
