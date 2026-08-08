package file

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"numen/internal/core/tool"
)

// ExecutionStore persists tool execution records as JSON Lines.
type ExecutionStore struct {
	root string
	mu   sync.RWMutex
}

func newExecutionStore(root string) (*ExecutionStore, error) {
	s := &ExecutionStore{root: root}
	if err := os.MkdirAll(filepath.Join(root, "executions"), 0o755); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *ExecutionStore) Record(r tool.ToolExecutionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return appendLine(filepath.Join(s.root, "executions", r.RunID+".jsonl"), r)
}

func (s *ExecutionStore) ListAll(query ...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	return s.scan(func(tool.ToolExecutionRecord) bool { return true }, query)
}

func (s *ExecutionStore) FindByRun(runID string, query ...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	lines, err := readLines(filepath.Join(s.root, "executions", runID+".jsonl"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []tool.ToolExecutionRecord{}, nil
		}
		return nil, err
	}
	out := make([]tool.ToolExecutionRecord, 0, len(lines))
	for _, line := range lines {
		var r tool.ToolExecutionRecord
		if err := json.Unmarshal(line, &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if len(query) == 0 {
		return out, nil
	}
	return tool.PageToolRecords(out, query[0]).Items, nil
}

func (s *ExecutionStore) FindBySession(sessionID string, query ...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	return s.scan(func(r tool.ToolExecutionRecord) bool { return r.SessionID == sessionID }, query)
}

func (s *ExecutionStore) FindByTool(toolName string, query ...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	return s.scan(func(r tool.ToolExecutionRecord) bool { return r.ToolName == toolName }, query)
}

func (s *ExecutionStore) FindByCall(callID string) (tool.ToolExecutionRecord, error) {
	all, err := s.scan(func(r tool.ToolExecutionRecord) bool { return r.CallID == callID }, nil)
	if err != nil {
		return tool.ToolExecutionRecord{}, err
	}
	if len(all) == 0 {
		return tool.ToolExecutionRecord{}, ErrNotFound
	}
	return all[0], nil
}

func (s *ExecutionStore) scan(match func(tool.ToolExecutionRecord) bool, query []tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	dir := filepath.Join(s.root, "executions")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]tool.ToolExecutionRecord, 0)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		lines, err := readLines(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		for _, line := range lines {
			var r tool.ToolExecutionRecord
			if err := json.Unmarshal(line, &r); err != nil {
				return nil, err
			}
			if match(r) {
				out = append(out, r)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].StartedAt.Before(out[j].StartedAt)
		}
		return out[i].RecordID < out[j].RecordID
	})
	if len(query) > 0 {
		return tool.PageToolRecords(out, query[0]).Items, nil
	}
	return out, nil
}
