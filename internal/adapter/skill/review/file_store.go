package review

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"numen/internal/core/skill"
)

// FileReviewStore persists review snapshots as JSON Lines under
// data-dir/reviews/<runID>.jsonl.
type FileReviewStore struct {
	root string
	mu   sync.RWMutex
}

// NewFileReviewStore creates a file-backed review store.
func NewFileReviewStore(root string) *FileReviewStore {
	return &FileReviewStore{root: root}
}

func (s *FileReviewStore) path(runID string) string {
	return filepath.Join(s.root, "reviews", runID+".jsonl")
}

// Save appends one review snapshot and keeps the latest state per review.
func (s *FileReviewStore) Save(r skill.ExperienceReview) error {
	if s.root == "" {
		return errors.New("review store root required")
	}
	if r.RunID == "" {
		return errors.New("runId required for review")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.path(r.RunID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	line, err := json.Marshal(r)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	content := append(existing, line...)
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// Get returns the latest snapshot for one review.
func (s *FileReviewStore) Get(reviewID string) (skill.ExperienceReview, error) {
	if reviewID == "" {
		return skill.ExperienceReview{}, skill.ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	all, err := s.scan()
	if err != nil {
		return skill.ExperienceReview{}, err
	}
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].ReviewID == reviewID {
			return all[i], nil
		}
	}
	return skill.ExperienceReview{}, skill.ErrNotFound
}

// ListByRun returns the latest snapshot per review for a run.
func (s *FileReviewStore) ListByRun(runID string) ([]skill.ExperienceReview, error) {
	if runID == "" {
		return nil, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	lines, err := readReviewLines(s.path(runID))
	if err != nil {
		return nil, err
	}
	return latestByID(lines), nil
}

func (s *FileReviewStore) scan() ([]skill.ExperienceReview, error) {
	dir := filepath.Join(s.root, "reviews")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var all []skill.ExperienceReview
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".jsonl" {
			continue
		}
		lines, err := readReviewLines(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		all = append(all, latestByID(lines)...)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].CreatedAt.Before(all[j].CreatedAt) })
	return all, nil
}

func readReviewLines(path string) ([]skill.ExperienceReview, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []skill.ExperienceReview
	for _, line := range splitLines(data) {
		var r skill.ExperienceReview
		if err := json.Unmarshal(line, &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func latestByID(all []skill.ExperienceReview) []skill.ExperienceReview {
	byID := map[string]skill.ExperienceReview{}
	for _, r := range all {
		if r.ReviewID != "" {
			byID[r.ReviewID] = r
		}
	}
	out := make([]skill.ExperienceReview, 0, len(byID))
	for _, r := range byID {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func splitLines(data []byte) [][]byte {
	if len(data) == 0 {
		return nil
	}
	out := [][]byte{}
	start := 0
	for i := 0; i < len(data); i++ {
		if data[i] == '\n' {
			if i > start {
				out = append(out, data[start:i])
			}
			start = i + 1
		}
	}
	if start < len(data) {
		out = append(out, data[start:])
	}
	return out
}
