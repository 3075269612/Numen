package memory

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Store persists session notes/todos and user memory as one JSON file.
type Store struct {
	mu   sync.Mutex
	path string
}

type fileData struct {
	Notes  map[string][]string          `json:"notes,omitempty"`
	Todos  map[string][]string          `json:"todos,omitempty"`
	Memory map[string]map[string]string `json:"memory,omitempty"`
}

func NewStore(path string) *Store {
	return &Store{path: path}
}

func (s *Store) WriteNote(_ string, sessionID, content string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.load()
	if err != nil {
		return err
	}
	data.Notes[sessionID] = append(data.Notes[sessionID], content)
	return s.save(data)
}

func (s *Store) WriteTodo(_ string, sessionID, task string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.load()
	if err != nil {
		return err
	}
	data.Todos[sessionID] = append(data.Todos[sessionID], task)
	return s.save(data)
}

func (s *Store) WriteMemory(userID, key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.load()
	if err != nil {
		return err
	}
	if data.Memory[userID] == nil {
		data.Memory[userID] = map[string]string{}
	}
	data.Memory[userID][key] = value
	return s.save(data)
}

func (s *Store) Recall(userID, sessionID string) (notes, todos []string, memory map[string]string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.load()
	if err != nil {
		return nil, nil, nil, err
	}
	notes = append([]string{}, data.Notes[sessionID]...)
	todos = append([]string{}, data.Todos[sessionID]...)
	memory = map[string]string{}
	for k, v := range data.Memory[userID] {
		memory[k] = v
	}
	return notes, todos, memory, nil
}

func (s *Store) load() (fileData, error) {
	data := fileData{
		Notes:  map[string][]string{},
		Todos:  map[string][]string{},
		Memory: map[string]map[string]string{},
	}
	if s.path == "" {
		return data, nil
	}
	b, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return data, nil
		}
		return data, err
	}
	if len(b) == 0 {
		return data, nil
	}
	if err := json.Unmarshal(b, &data); err != nil {
		return data, err
	}
	if data.Notes == nil {
		data.Notes = map[string][]string{}
	}
	if data.Todos == nil {
		data.Todos = map[string][]string{}
	}
	if data.Memory == nil {
		data.Memory = map[string]map[string]string{}
	}
	return data, nil
}

func (s *Store) save(data fileData) error {
	if s.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".tmp-*")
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
	return os.Rename(tmpName, s.path)
}
