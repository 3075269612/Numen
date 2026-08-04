package file

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sync"

	"numen/internal/core/artifact"
)

var ErrNotFound = errors.New("record not found")

var artifactIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func safeArtifactID(id string) bool {
	return artifactIDRe.MatchString(id)
}

// Store persists tool artifacts as JSON files under root/artifacts/.
type Store struct {
	root string
	mu   sync.RWMutex
}

func NewStore(root string) (*Store, error) {
	s := &Store{root: root}
	if err := os.MkdirAll(filepath.Join(root, "artifacts"), 0o755); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Create(a artifact.ToolArtifact) error {
	if !safeArtifactID(a.ArtifactID) {
		return errors.New("invalid artifact id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	path := filepath.Join(s.root, "artifacts", a.ArtifactID+".json")
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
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

func (s *Store) Get(id string) (artifact.ToolArtifact, error) {
	if !safeArtifactID(id) {
		return artifact.ToolArtifact{}, ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	var a artifact.ToolArtifact
	if err := readJSON(filepath.Join(s.root, "artifacts", id+".json"), &a); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return artifact.ToolArtifact{}, ErrNotFound
		}
		return artifact.ToolArtifact{}, err
	}
	return a, nil
}

func (s *Store) FindByCall(callID string) (artifact.ToolArtifact, error) {
	if !safeArtifactID(callID) {
		return artifact.ToolArtifact{}, ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	dir := filepath.Join(s.root, "artifacts")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return artifact.ToolArtifact{}, err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		var a artifact.ToolArtifact
		if err := readJSON(filepath.Join(dir, e.Name()), &a); err != nil {
			return artifact.ToolArtifact{}, err
		}
		if a.CallID == callID {
			return a, nil
		}
	}
	return artifact.ToolArtifact{}, ErrNotFound
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
