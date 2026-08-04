package memory

import "sync"

// MemoryWritePolicy controls which user may write which memory category.
type MemoryWritePolicy interface {
	Allowed(userID string, category MemoryCategory) bool
	BanCategory(userID string, category MemoryCategory)
}

// MapMemoryWritePolicy is an in-memory user/category ban policy.
type MapMemoryWritePolicy struct {
	mu   sync.RWMutex
	bans map[string]map[MemoryCategory]bool
}

// NewMapMemoryWritePolicy creates an empty policy.
func NewMapMemoryWritePolicy() *MapMemoryWritePolicy {
	return &MapMemoryWritePolicy{bans: map[string]map[MemoryCategory]bool{}}
}

func (p *MapMemoryWritePolicy) Allowed(userID string, category MemoryCategory) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	userBans, ok := p.bans[userID]
	if !ok {
		return true
	}
	return !userBans[category]
}

func (p *MapMemoryWritePolicy) BanCategory(userID string, category MemoryCategory) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.bans[userID] == nil {
		p.bans[userID] = map[MemoryCategory]bool{}
	}
	p.bans[userID][category] = true
}
