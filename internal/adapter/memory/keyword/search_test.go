package keyword

import (
	"fmt"
	"testing"

	memmemory "numen/internal/adapter/memory/memory"
	"numen/internal/core/memory"
)

// BenchmarkSearch10k measures keyword search latency at the planned scale.
func BenchmarkSearch10k(b *testing.B) {
	store := memmemory.New()
	for i := 0; i < 10000; i++ {
		req := memory.MemoryWriteRequest{
			UserID: "u1", RoleID: "r1", Category: memory.CategoryEvent,
			Content: fmt.Sprintf("fact %d", i), SourceTraceID: "bench", Confidence: 80,
		}
		if _, err := store.Write(req); err != nil {
			b.Fatal(err)
		}
	}
	searcher := &Search{Store: store}
	query := memory.MemorySearchQuery{UserID: "u1", RoleID: "r1", Query: "fact 5000"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := searcher.Search(query); err != nil {
			b.Fatal(err)
		}
	}
}
