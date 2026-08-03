package defaultcompress

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	corectx "numen/internal/core/context"
)

// CheckpointStore persists compression checkpoints under a data root.
type CheckpointStore struct {
	root string
	mu   sync.RWMutex
}

// NewCheckpointStore creates the checkpoint root.
func NewCheckpointStore(root string) (*CheckpointStore, error) {
	if err := os.MkdirAll(filepath.Join(root, "context"), 0o755); err != nil {
		return nil, err
	}
	return &CheckpointStore{root: root}, nil
}

func (s *CheckpointStore) Save(c corectx.ContextCheckpoint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Join(s.root, "context", c.SessionID, "checkpoints")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, c.CheckpointID+".json")
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func (s *CheckpointStore) Get(checkpointID string) (corectx.ContextCheckpoint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	root := filepath.Join(s.root, "context")
	entries, err := os.ReadDir(root)
	if err != nil {
		return corectx.ContextCheckpoint{}, corectx.ErrNotFound
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name(), "checkpoints")
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, f := range files {
			if strings.TrimSuffix(f.Name(), ".json") == checkpointID {
				var c corectx.ContextCheckpoint
				b, err := os.ReadFile(filepath.Join(dir, f.Name()))
				if err != nil {
					continue
				}
				if err := json.Unmarshal(b, &c); err == nil {
					c.FilePath = filepath.Join(dir, f.Name())
					return c, nil
				}
			}
		}
	}
	return corectx.ContextCheckpoint{}, corectx.ErrNotFound
}

func (s *CheckpointStore) ListBySession(sessionID string) ([]corectx.ContextCheckpoint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	dir := filepath.Join(s.root, "context", sessionID, "checkpoints")
	files, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []corectx.ContextCheckpoint{}, nil
		}
		return nil, err
	}
	out := make([]corectx.ContextCheckpoint, 0, len(files))
	for _, f := range files {
		if filepath.Ext(f.Name()) != ".json" {
			continue
		}
		var c corectx.ContextCheckpoint
		b, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			continue
		}
		if err := json.Unmarshal(b, &c); err == nil {
			c.FilePath = filepath.Join(dir, f.Name())
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}
