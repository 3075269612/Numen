package tool

import "time"

// ToolExecutionRecord is the persisted per-call execution record.
type ToolExecutionRecord struct {
	RecordID      string       `json:"recordId"`
	RunID         string       `json:"runId"`
	SessionID     string       `json:"sessionId"`
	UserID        string       `json:"userId"`
	CallID        string       `json:"callId"`
	ToolName      string       `json:"toolName"`
	Status        ResultStatus `json:"status"`
	Code          string       `json:"code,omitempty"`
	ResultSummary string       `json:"resultSummary,omitempty"`
	ArtifactRef   string       `json:"artifactRef,omitempty"`
	TraceID       string       `json:"traceId,omitempty"`
	StartedAt     time.Time    `json:"startedAt,omitempty"`
	FinishedAt    time.Time    `json:"finishedAt,omitempty"`
}

// ToolExecutionStore persists and queries tool execution records.
type ToolExecutionStore interface {
	Record(ToolExecutionRecord) error
	FindByRun(runID string) ([]ToolExecutionRecord, error)
	FindBySession(sessionID string) ([]ToolExecutionRecord, error)
	FindByTool(toolName string) ([]ToolExecutionRecord, error)
	FindByCall(callID string) (ToolExecutionRecord, error)
}
