package index

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"numen/internal/core/memory"
)

const defaultBatchSize = 1

// Index stores derived memory embeddings locally.
type Index struct {
	mu        sync.RWMutex
	root      string
	memory    bool
	entries   map[string][]memory.SemanticIndexEntry
	Embedder  memory.EmbeddingProvider
	BatchSize int
}

// New creates a file-backed semantic index under root.
func New(root string) *Index {
	return &Index{root: root, BatchSize: defaultBatchSize}
}

// NewMemory creates a process-scoped semantic index.
func NewMemory() *Index {
	return &Index{memory: true, entries: map[string][]memory.SemanticIndexEntry{}, BatchSize: defaultBatchSize}
}

func (s *Index) key(userID, roleID string, category memory.MemoryCategory) string {
	return userID + ":" + roleID + ":" + string(category)
}

func (s *Index) path(key string) string {
	parts := strings.SplitN(key, ":", 3)
	return filepath.Join(s.root, "memory-semantic", parts[0], parts[1], parts[2]+".json")
}

func (s *Index) Has(userID, roleID string, category memory.MemoryCategory) bool {
	k := s.key(userID, roleID, category)
	if s.memory {
		s.mu.RLock()
		defer s.mu.RUnlock()
		if category != "" {
			_, ok := s.entries[k]
			return ok
		}
		prefix := userID + ":" + roleID + ":"
		for key := range s.entries {
			if strings.HasPrefix(key, prefix) {
				return true
			}
		}
		return false
	}
	if category != "" {
		_, err := os.Stat(s.path(k))
		return err == nil
	}
	dir := filepath.Join(s.root, "memory-semantic", userID, roleID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	return len(entries) > 0
}

func (s *Index) Rebuild(ctx context.Context, entries []memory.MemoryEntry) error {
	if s.Embedder == nil {
		return memory.ErrSemanticUnavailable
	}
	groups := map[string][]memory.MemoryEntry{}
	for _, e := range entries {
		k := s.key(e.UserID, e.RoleID, e.Category)
		groups[k] = append(groups[k], e)
	}
	for k, group := range groups {
		indexed, err := s.embedEntries(ctx, group)
		if err != nil {
			return err
		}
		if err := s.writeGroup(k, indexed); err != nil {
			return err
		}
	}
	return nil
}

func (s *Index) Upsert(ctx context.Context, entry memory.MemoryEntry) error {
	if s.Embedder == nil {
		return memory.ErrSemanticUnavailable
	}
	vectors, err := s.Embedder.Embed(ctx, []string{entry.Content})
	if err != nil || len(vectors) == 0 {
		if err == nil {
			err = memory.ErrSemanticUnavailable
		}
		return err
	}
	k := s.key(entry.UserID, entry.RoleID, entry.Category)
	entries, err := s.loadGroup(k)
	if err != nil {
		return err
	}
	replaced := false
	for i := range entries {
		if entries[i].Entry.MemoryID == entry.MemoryID {
			entries[i] = memory.SemanticIndexEntry{Entry: entry, Vector: vectors[0], Version: 1, UpdatedAt: time.Now()}
			replaced = true
			break
		}
	}
	if !replaced {
		entries = append(entries, memory.SemanticIndexEntry{Entry: entry, Vector: vectors[0], Version: 1, UpdatedAt: time.Now()})
	}
	return s.writeGroup(k, entries)
}

func (s *Index) SearchSimilar(ctx context.Context, query memory.MemorySearchQuery, embedding []float32, minSimilarity float64, limit int) ([]memory.SemanticHit, error) {
	var groups [][]memory.SemanticIndexEntry
	if query.Category != "" {
		entries, err := s.loadGroup(s.key(query.UserID, query.RoleID, query.Category))
		if err != nil {
			return nil, err
		}
		groups = append(groups, entries)
	} else {
		if s.memory {
			s.mu.RLock()
			prefix := query.UserID + ":" + query.RoleID + ":"
			for k, entries := range s.entries {
				if strings.HasPrefix(k, prefix) {
					groups = append(groups, append([]memory.SemanticIndexEntry(nil), entries...))
				}
			}
			s.mu.RUnlock()
		} else {
			files, err := s.roleFiles(query.UserID, query.RoleID)
			if err != nil {
				return nil, err
			}
			for _, f := range files {
				entries, err := s.loadPath(f)
				if err != nil {
					return nil, err
				}
				groups = append(groups, entries)
			}
		}
	}
	var out []memory.SemanticHit
	for _, entries := range groups {
		for _, e := range entries {
			if e.Entry.Archived {
				continue
			}
			score := memory.CosineSimilarity(embedding, e.Vector)
			if score < minSimilarity {
				continue
			}
			out = append(out, memory.SemanticHit{Entry: e.Entry, Score: score})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *Index) roleFiles(userID, roleID string) ([]string, error) {
	if s.memory {
		return nil, nil
	}
	dir := filepath.Join(s.root, "memory-semantic", userID, roleID)
	items, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, item := range items {
		if !item.IsDir() && strings.HasSuffix(item.Name(), ".json") {
			out = append(out, filepath.Join(dir, item.Name()))
		}
	}
	return out, nil
}

func (s *Index) loadPath(path string) ([]memory.SemanticIndexEntry, error) {
	if s.memory {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []memory.SemanticIndexEntry
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Index) embedEntries(ctx context.Context, entries []memory.MemoryEntry) ([]memory.SemanticIndexEntry, error) {
	batch := s.BatchSize
	if batch <= 0 {
		batch = defaultBatchSize
	}
	out := make([]memory.SemanticIndexEntry, 0, len(entries))
	for i := 0; i < len(entries); i += batch {
		end := i + batch
		if end > len(entries) {
			end = len(entries)
		}
		texts := make([]string, 0, end-i)
		for _, e := range entries[i:end] {
			texts = append(texts, e.Content)
		}
		vectors, err := s.Embedder.Embed(ctx, texts)
		if err != nil {
			return nil, err
		}
		if len(vectors) != end-i {
			return nil, memory.ErrSemanticUnavailable
		}
		for j, e := range entries[i:end] {
			out = append(out, memory.SemanticIndexEntry{
				Entry: e, Vector: vectors[j], Version: 1, UpdatedAt: time.Now(),
			})
		}
	}
	return out, nil
}

func (s *Index) loadGroup(key string) ([]memory.SemanticIndexEntry, error) {
	if s.memory {
		s.mu.RLock()
		defer s.mu.RUnlock()
		return append([]memory.SemanticIndexEntry(nil), s.entries[key]...), nil
	}
	data, err := os.ReadFile(s.path(key))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []memory.SemanticIndexEntry
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Index) writeGroup(key string, entries []memory.SemanticIndexEntry) error {
	if s.memory {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.entries[key] = append([]memory.SemanticIndexEntry(nil), entries...)
		return nil
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	path := s.path(key)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
