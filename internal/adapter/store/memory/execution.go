package memory

import (
	"sort"
	"sync"

	"numen/internal/core/tool"
)

// ExecutionStore keeps tool execution records in memory.
type ExecutionStore struct {
	mu      sync.RWMutex
	records map[string]tool.ToolExecutionRecord
}

func NewExecutionStore() *ExecutionStore {
	return &ExecutionStore{records: map[string]tool.ToolExecutionRecord{}}
}

func (s *ExecutionStore) Record(r tool.ToolExecutionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records[r.RecordID] = r
	return nil
}

func (s *ExecutionStore) ListAll(query ...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.filter(func(tool.ToolExecutionRecord) bool { return true }, query)
}

func (s *ExecutionStore) FindByRun(runID string, query ...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.filter(func(r tool.ToolExecutionRecord) bool { return r.RunID == runID }, query)
}

func (s *ExecutionStore) FindBySession(sessionID string, query ...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.filter(func(r tool.ToolExecutionRecord) bool { return r.SessionID == sessionID }, query)
}

func (s *ExecutionStore) FindByTool(toolName string, query ...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.filter(func(r tool.ToolExecutionRecord) bool { return r.ToolName == toolName }, query)
}

func (s *ExecutionStore) FindByCall(callID string) (tool.ToolExecutionRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.records {
		if r.CallID == callID {
			return r, nil
		}
	}
	return tool.ToolExecutionRecord{}, ErrNotFound
}

func (s *ExecutionStore) filter(match func(tool.ToolExecutionRecord) bool, query []tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	out := make([]tool.ToolExecutionRecord, 0)
	for _, r := range s.records {
		if match(r) {
			out = append(out, r)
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
