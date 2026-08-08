package file

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"numen/internal/core/approval"
	"numen/internal/core/run"
)

var ErrNotFound = errors.New("record not found")

// RunStore persists runs as JSON Lines files under root/runs/<runID>.jsonl.
type RunStore struct {
	root string
	mu   sync.RWMutex
}

func newRunStore(root string) (*RunStore, error) {
	s := &RunStore{root: root}
	if err := os.MkdirAll(filepath.Join(root, "runs"), 0o755); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *RunStore) runPath(id run.ID) string {
	return filepath.Join(s.root, "runs", string(id)+".jsonl")
}

func (s *RunStore) Create(r run.Run) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return appendLine(s.runPath(r.RunID), r)
}

func (s *RunStore) Get(id run.ID) (run.Run, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var r run.Run
	if err := readLastLine(s.runPath(id), &r); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return run.Run{}, ErrNotFound
		}
		return run.Run{}, err
	}
	return r, nil
}

func (s *RunStore) List() ([]run.Run, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries, err := os.ReadDir(filepath.Join(s.root, "runs"))
	if err != nil {
		return nil, err
	}
	out := make([]run.Run, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		var r run.Run
		if err := readLastLine(filepath.Join(s.root, "runs", e.Name()), &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (s *RunStore) ListBySession(sessionID run.SessionID) ([]run.Run, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries, err := os.ReadDir(filepath.Join(s.root, "runs"))
	if err != nil {
		return nil, err
	}
	out := make([]run.Run, 0)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		var r run.Run
		if err := readLastLine(filepath.Join(s.root, "runs", e.Name()), &r); err != nil {
			return nil, err
		}
		if r.SessionID == sessionID {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (s *RunStore) Update(r run.Run) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return appendLine(s.runPath(r.RunID), r)
}

func (s *RunStore) UpdateIfNotTerminal(r run.Run) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var cur run.Run
	if err := readLastLine(s.runPath(r.RunID), &cur); err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, ErrNotFound) {
			return false, ErrNotFound
		}
		return false, err
	}
	if cur.Status.IsTerminal() {
		return false, nil
	}
	if err := appendLine(s.runPath(r.RunID), r); err != nil {
		return false, err
	}
	return true, nil
}

// TraceStore persists traces as JSON Lines under root/traces/<runID>.jsonl.
type TraceStore struct {
	root string
	mu   sync.RWMutex
}

func newTraceStore(root string) (*TraceStore, error) {
	s := &TraceStore{root: root}
	if err := os.MkdirAll(filepath.Join(root, "traces"), 0o755); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *TraceStore) Append(t run.Trace) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.root, "traces", t.RunID+".jsonl")
	if t.Step < 0 {
		lines, _ := readLines(path)
		t.Step = len(lines)
	}
	return appendLine(path, t)
}

func (s *TraceStore) ListAll(query ...run.TraceQuery) ([]run.Trace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	dir := filepath.Join(s.root, "traces")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []run.Trace
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		lines, err := readLines(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		for _, line := range lines {
			var t run.Trace
			if err := json.Unmarshal(line, &t); err != nil {
				return nil, err
			}
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Timestamp.Equal(out[j].Timestamp) {
			return out[i].Timestamp.Before(out[j].Timestamp)
		}
		if out[i].Step != out[j].Step {
			return out[i].Step < out[j].Step
		}
		return out[i].TraceID < out[j].TraceID
	})
	if len(query) == 0 {
		return out, nil
	}
	return run.PageTraces(out, query[0]).Items, nil
}

func (s *TraceStore) ListByRun(runID string, query ...run.TraceQuery) ([]run.Trace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	lines, err := readLines(filepath.Join(s.root, "traces", runID+".jsonl"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []run.Trace{}, nil
		}
		return nil, err
	}
	out := make([]run.Trace, 0, len(lines))
	for _, line := range lines {
		var t run.Trace
		if err := json.Unmarshal(line, &t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if len(query) == 0 {
		return out, nil
	}
	return run.PageTraces(out, query[0]).Items, nil
}

func (s *TraceStore) ListBySession(sessionID string, query ...run.TraceQuery) ([]run.Trace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	dir := filepath.Join(s.root, "traces")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]run.Trace, 0)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		lines, err := readLines(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		for _, line := range lines {
			var t run.Trace
			if err := json.Unmarshal(line, &t); err != nil {
				return nil, err
			}
			if t.SessionID == sessionID {
				out = append(out, t)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Timestamp.Equal(out[j].Timestamp) {
			return out[i].Timestamp.Before(out[j].Timestamp)
		}
		if out[i].Step != out[j].Step {
			return out[i].Step < out[j].Step
		}
		return out[i].TraceID < out[j].TraceID
	})
	if len(query) == 0 {
		return out, nil
	}
	return run.PageTraces(out, query[0]).Items, nil
}

func (s *TraceStore) Get(traceID string) (run.Trace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	dir := filepath.Join(s.root, "traces")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return run.Trace{}, err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		lines, err := readLines(filepath.Join(dir, e.Name()))
		if err != nil {
			return run.Trace{}, err
		}
		for _, line := range lines {
			var t run.Trace
			if err := json.Unmarshal(line, &t); err != nil {
				return run.Trace{}, err
			}
			if t.TraceID == traceID {
				return t, nil
			}
		}
	}
	return run.Trace{}, ErrNotFound
}

// ApprovalStore persists approvals as JSON Lines under root/approvals/<id>.jsonl.
type ApprovalStore struct {
	root string
	mu   sync.RWMutex
}

func newApprovalStore(root string) (*ApprovalStore, error) {
	s := &ApprovalStore{root: root}
	if err := os.MkdirAll(filepath.Join(root, "approvals"), 0o755); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *ApprovalStore) approvalPath(id string) string {
	return filepath.Join(s.root, "approvals", id+".jsonl")
}

func (s *ApprovalStore) Create(a approval.Request) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return appendLine(s.approvalPath(a.ApprovalID), a)
}

func (s *ApprovalStore) Get(id string) (approval.Request, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var a approval.Request
	if err := readLastLine(s.approvalPath(id), &a); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return approval.Request{}, approval.ErrNotFound
		}
		return approval.Request{}, err
	}
	return a, nil
}

func (s *ApprovalStore) GetByCallID(callID string) (approval.Request, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	dir := filepath.Join(s.root, "approvals")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return approval.Request{}, err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		var a approval.Request
		if err := readLastLine(filepath.Join(dir, e.Name()), &a); err != nil {
			return approval.Request{}, err
		}
		if a.CallID == callID {
			return a, nil
		}
	}
	return approval.Request{}, approval.ErrNotFound
}

func (s *ApprovalStore) List(status string) ([]approval.Request, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	dir := filepath.Join(s.root, "approvals")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]approval.Request, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		var a approval.Request
		if err := readLastLine(filepath.Join(dir, e.Name()), &a); err != nil {
			return nil, err
		}
		if status == "" || string(a.Status) == status {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ApprovalID < out[j].ApprovalID })
	return out, nil
}

func (s *ApprovalStore) Update(a approval.Request) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return appendLine(s.approvalPath(a.ApprovalID), a)
}

// Stores bundles the three persistence contracts for the file mode.
type Stores struct {
	Runs       *RunStore
	Traces     *TraceStore
	Approvals  *ApprovalStore
	Executions *ExecutionStore
}

func New(root string) (*Stores, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	r, err := newRunStore(root)
	if err != nil {
		return nil, err
	}
	t, err := newTraceStore(root)
	if err != nil {
		return nil, err
	}
	a, err := newApprovalStore(root)
	if err != nil {
		return nil, err
	}
	e, err := newExecutionStore(root)
	if err != nil {
		return nil, err
	}
	return &Stores{Runs: r, Traces: t, Approvals: a, Executions: e}, nil
}

// appendLine appends one JSON record and atomically replaces the JSON Lines file.
func appendLine(path string, v any) error {
	line, err := json.Marshal(v)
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
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func readLines(path string) ([][]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return nil, nil
	}
	return bytes.Split(b, []byte{'\n'}), nil
}

func readLastLine(path string, v any) error {
	lines, err := readLines(path)
	if err != nil {
		return err
	}
	if len(lines) == 0 {
		return ErrNotFound
	}
	return json.Unmarshal(lines[len(lines)-1], v)
}
