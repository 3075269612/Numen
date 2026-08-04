package memory

import (
	"testing"

	"numen/internal/core/memory"
)

func TestWriteRetrieveAndArchive(t *testing.T) {
	s := New()
	req := memory.MemoryWriteRequest{
		UserID: "u1", RoleID: "default", Category: memory.CategoryPreference,
		Content: "likes tea", SourceTraceID: "trace-1", Confidence: 80,
	}
	res, err := s.Write(req)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := s.Read("u1", res.MemoryID)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Content != "likes tea" || entry.Archived {
		t.Fatalf("unexpected entry %+v", entry)
	}
	if _, err := s.Archive("u1", res.MemoryID); err != nil {
		t.Fatal(err)
	}
	search, err := s.Search(memory.MemorySearchQuery{UserID: "u1", RoleID: "default", Query: "tea"})
	if err != nil {
		t.Fatal(err)
	}
	if search.Total != 0 {
		t.Fatalf("archived entry should not be returned, got %+v", search)
	}
}
