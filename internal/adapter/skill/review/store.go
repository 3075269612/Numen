package review

import (
	"sort"
	"sync"

	"numen/internal/core/skill"
)

// MemoryReviewStore is the process-scoped review store.
type MemoryReviewStore struct {
	mu    sync.RWMutex
	byID  map[string]skill.ExperienceReview
	byRun map[string][]string
}

// NewMemoryReviewStore creates an empty review store.
func NewMemoryReviewStore() *MemoryReviewStore {
	return &MemoryReviewStore{
		byID:  map[string]skill.ExperienceReview{},
		byRun: map[string][]string{},
	}
}

func (s *MemoryReviewStore) Save(r skill.ExperienceReview) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[r.ReviewID] = r
	found := false
	for _, id := range s.byRun[r.RunID] {
		if id == r.ReviewID {
			found = true
			break
		}
	}
	if !found {
		s.byRun[r.RunID] = append(s.byRun[r.RunID], r.ReviewID)
	}
	return nil
}

func (s *MemoryReviewStore) Get(reviewID string) (skill.ExperienceReview, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.byID[reviewID]
	if !ok {
		return skill.ExperienceReview{}, skill.ErrNotFound
	}
	return r, nil
}

func (s *MemoryReviewStore) ListByRun(runID string) ([]skill.ExperienceReview, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := s.byRun[runID]
	out := make([]skill.ExperienceReview, 0, len(ids))
	for _, id := range ids {
		if r, ok := s.byID[id]; ok {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}
