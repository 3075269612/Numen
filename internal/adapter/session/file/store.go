package file

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	corectx "numen/internal/core/context"
)

// Store persists sessions and JSONL message history under one root directory.
type Store struct {
	root string
	mu   sync.RWMutex
}

// New creates the session storage root.
func New(root string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(root, "sessions"), 0o755); err != nil {
		return nil, err
	}
	return &Store{root: root}, nil
}

func (s *Store) sessionPath(id string) string {
	return filepath.Join(s.root, "sessions", id+".json")
}

func (s *Store) messagesPath(id string) string {
	return filepath.Join(s.root, "sessions", id+".messages.jsonl")
}

func (s *Store) Create(session corectx.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := os.Stat(s.sessionPath(session.SessionID)); err == nil {
		return corectx.ErrNotFound
	}
	return writeJSONAtomic(s.sessionPath(session.SessionID), session)
}

func (s *Store) Get(sessionID string) (corectx.Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var session corectx.Session
	if err := readJSON(s.sessionPath(sessionID), &session); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return corectx.Session{}, corectx.ErrNotFound
		}
		return corectx.Session{}, err
	}
	return session, nil
}

func (s *Store) AppendMessage(sessionID string, m corectx.Message) error {
	if err := corectx.ValidateMessage(m); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var session corectx.Session
	if err := readJSON(s.sessionPath(sessionID), &session); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return corectx.ErrNotFound
		}
		return err
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now()
	}
	session.MessageCount++
	session.LastMessageAt = m.CreatedAt
	if err := appendJSONL(s.messagesPath(sessionID), m); err != nil {
		return err
	}
	return writeJSONAtomic(s.sessionPath(sessionID), session)
}

func (s *Store) LoadMessages(sessionID string) ([]corectx.Message, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, err := os.Stat(s.sessionPath(sessionID)); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, corectx.ErrNotFound
		}
		return nil, err
	}
	lines, err := readLines(s.messagesPath(sessionID))
	if err != nil {
		return nil, err
	}
	out := make([]corectx.Message, 0, len(lines))
	for _, line := range lines {
		var m corectx.Message
		if err := json.Unmarshal(line, &m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (s *Store) UpdateLastMessageAt(sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var session corectx.Session
	if err := readJSON(s.sessionPath(sessionID), &session); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return corectx.ErrNotFound
		}
		return err
	}
	session.LastMessageAt = time.Now()
	return writeJSONAtomic(s.sessionPath(sessionID), session)
}

func (s *Store) ListByUser(userID string) ([]corectx.Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries, err := os.ReadDir(filepath.Join(s.root, "sessions"))
	if err != nil {
		return nil, err
	}
	out := make([]corectx.Session, 0)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		var session corectx.Session
		if err := readJSON(filepath.Join(s.root, "sessions", e.Name()), &session); err != nil {
			return nil, err
		}
		if session.UserID == userID {
			out = append(out, session)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastMessageAt.After(out[j].LastMessageAt) })
	return out, nil
}

func appendJSONL(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	existing, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	content := append(existing, b...)
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func writeJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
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

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func readLines(path string) ([][]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	var out [][]byte
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) > 0 {
			out = append(out, append([]byte(nil), line...))
		}
	}
	return out, scanner.Err()
}
