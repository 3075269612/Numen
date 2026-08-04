package memory

import "testing"

func TestMapMemoryWritePolicy(t *testing.T) {
	p := NewMapMemoryWritePolicy()
	if !p.Allowed("alice", CategoryProfile) {
		t.Fatal("category should be allowed by default")
	}
	p.BanCategory("alice", CategoryProfile)
	if p.Allowed("alice", CategoryProfile) {
		t.Fatal("banned category still allowed")
	}
	if !p.Allowed("alice", CategoryEvent) {
		t.Fatal("non-banned category should remain allowed")
	}
	if !p.Allowed("bob", CategoryProfile) {
		t.Fatal("ban should be user-scoped")
	}
}
