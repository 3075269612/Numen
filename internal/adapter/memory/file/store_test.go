package file

import (
	"path/filepath"
	"testing"

	"numen/internal/core/memory"
)

func TestPathSafetyRejection(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	req := memory.MemoryWriteRequest{
		UserID: "../bad", RoleID: "r1", Category: memory.CategoryEvent,
		Content: "x", SourceTraceID: "t1",
	}
	if _, err := s.Write(req); err == nil {
		t.Fatal("path escape should be rejected")
	}
}

func TestWriteReadArchiveSearch(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	req := memory.MemoryWriteRequest{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryEvent,
		Content: "completed validation", SourceTraceID: "t1", Confidence: 90,
	}
	res, err := s.Write(req)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := s.Read("u1", res.MemoryID)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Content != "completed validation" {
		t.Fatalf("content mismatch: %+v", entry)
	}
	dup, err := s.Write(req)
	if err != nil || !dup.Success || dup.DuplicateOf == "" {
		t.Fatalf("duplicate not detected: %+v err=%v", dup, err)
	}
	if _, err := s.Archive("u1", res.MemoryID); err != nil {
		t.Fatal(err)
	}
	search, err := s.Search(memory.MemorySearchQuery{UserID: "u1", RoleID: "r1", Query: "validation"})
	if err != nil {
		t.Fatal(err)
	}
	if len(search.Entries) != 0 {
		t.Fatalf("archived entry still searchable: %+v", search.Entries)
	}
}

func TestRestartPersistence(t *testing.T) {
	root := t.TempDir()
	s1, _ := New(root)
	req := memory.MemoryWriteRequest{UserID: "u1", RoleID: "r1", Category: memory.CategoryEvent, Content: "persist", SourceTraceID: "t1"}
	res, err := s1.Write(req)
	if err != nil {
		t.Fatal(err)
	}
	s2, _ := New(root)
	entry, err := s2.Read("u1", res.MemoryID)
	if err != nil || entry.Content != "persist" {
		t.Fatalf("restart lost memory: %+v err=%v", entry, err)
	}
}

func TestSourcesPersistAcrossRestart(t *testing.T) {
	root := t.TempDir()
	s1, _ := New(root)
	req := memory.MemoryWriteRequest{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryEvent,
		Content: "fact", SourceSessionID: "s1", SourceTraceID: "t1", Confidence: 80,
	}
	res, err := s1.Write(req)
	if err != nil {
		t.Fatal(err)
	}
	dup, err := s1.Write(req)
	if err != nil {
		t.Fatal(err)
	}
	if dup.Outcome != memory.OutcomeDuplicate || dup.Confidence != 85 {
		t.Fatalf("duplicate did not strengthen confidence: %+v", dup)
	}
	s2, _ := New(root)
	entry, err := s2.Read("u1", res.MemoryID)
	if err != nil {
		t.Fatal(err)
	}
	if len(entry.Sources) != 2 || entry.Sources[0].TraceID != "t1" {
		t.Fatalf("sources not persisted: %+v", entry)
	}
}

var _ = filepath.Join
