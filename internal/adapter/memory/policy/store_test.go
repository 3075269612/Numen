package policy

import (
	"testing"

	"numen/internal/core/memory"
)

type memoryStoreStub struct{}

func (memoryStoreStub) Write(req memory.MemoryWriteRequest) (memory.MemoryWriteResult, error) {
	return memory.MemoryWriteResult{MemoryID: "mem-1", Success: true}, nil
}
func (memoryStoreStub) Update(req memory.MemoryUpdateRequest) (memory.MemoryEntry, error) {
	return memory.MemoryEntry{}, nil
}
func (memoryStoreStub) Archive(userID, memoryID string) (memory.MemoryEntry, error) {
	return memory.MemoryEntry{}, nil
}
func (memoryStoreStub) Read(userID, memoryID string) (memory.MemoryEntry, error) {
	return memory.MemoryEntry{}, nil
}
func (memoryStoreStub) Search(q memory.MemorySearchQuery) (memory.MemorySearchResult, error) {
	return memory.MemorySearchResult{}, nil
}

func TestPolicyStoreDeniesBannedCategory(t *testing.T) {
	p := memory.NewMapMemoryWritePolicy()
	p.BanCategory("alice", memory.CategoryProfile)
	s := &PolicyStore{Store: memoryStoreStub{}, Policy: p}
	_, err := s.Write(memory.MemoryWriteRequest{
		UserID: "alice", RoleID: "assistant", Category: memory.CategoryProfile,
		Content: "x", SourceTraceID: "trace-1",
	})
	if err == nil {
		t.Fatal("banned category write accepted")
	}
}

func TestPolicyStoreAllowsAllowedCategory(t *testing.T) {
	p := memory.NewMapMemoryWritePolicy()
	p.BanCategory("alice", memory.CategoryProfile)
	s := &PolicyStore{Store: memoryStoreStub{}, Policy: p}
	res, err := s.Write(memory.MemoryWriteRequest{
		UserID: "alice", RoleID: "assistant", Category: memory.CategoryEvent,
		Content: "x", SourceTraceID: "trace-1",
	})
	if err != nil || !res.Success {
		t.Fatalf("allowed write failed: %v", err)
	}
}
