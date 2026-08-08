package run

import (
	"encoding/json"
	"time"

	"numen/internal/core/entry"
	"numen/internal/core/tool"
)

// ID identifies a single run.
type ID string

// SessionID and UserID form the run context required by the spec.
type SessionID string

type UserID string

// Status describes the run lifecycle.
type Status string

const (
	StatusPending        Status = "pending"
	StatusRunning        Status = "running"
	StatusSucceeded      Status = "succeeded"
	StatusFailed         Status = "failed"
	StatusCancelled      Status = "cancelled"
	StatusTimedOut       Status = "timed_out"
	StatusInterrupted    Status = "interrupted"
	StatusBudgetExceeded Status = "budget_exceeded"
)

// Stage is the fine-grained lifecycle phase of an agent run.
type Stage string

const (
	StageStarted               Stage = "started"
	StagePromptBuilt           Stage = "prompt_built"
	StageModelRequested        Stage = "model_requested"
	StageModelResponded        Stage = "model_responded"
	StageToolCallReceived      Stage = "tool_call_received"
	StageToolExecutionStarted  Stage = "tool_execution_started"
	StageToolExecutionFinished Stage = "tool_execution_finished"
	StagePermissionDenied      Stage = "permission_denied"
	StageContextCompressed     Stage = "context_compressed"
	StageSessionPersisted      Stage = "session_persisted"
	StageFinalResponse         Stage = "final_response"
	StageFailed                Stage = "failed"
	StageInterrupted           Stage = "interrupted"
	StageBudgetExceeded        Stage = "budget_exceeded"
)

// Duration marshals as a Go duration string in JSON contracts.
type Duration time.Duration

func (d Duration) String() string { return time.Duration(d).String() }

func (d Duration) Std() time.Duration { return time.Duration(d) }

func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return err
	}
	*d = Duration(v)
	return nil
}

// ModelCallMetric captures one model call's usage and latency for a run.
type ModelCallMetric struct {
	InputTokens       int      `json:"inputTokens"`
	OutputTokens      int      `json:"outputTokens"`
	FirstTokenLatency Duration `json:"firstTokenLatency"`
	TotalLatency      Duration `json:"totalLatency"`
	FinishReason      string   `json:"finishReason,omitempty"`
	Error             string   `json:"error,omitempty"`
}

// Result is the structured run outcome.
type Result struct {
	Kind    string `json:"kind"`
	Message string `json:"message,omitempty"`
}

// Run is the root entity for agent execution.
type Run struct {
	RunID              ID                `json:"runId"`
	SessionID          SessionID         `json:"sessionId"`
	UserID             UserID            `json:"userId"`
	RoleID             string            `json:"roleId,omitempty"`
	Entry              entry.Source      `json:"entry,omitempty"`
	Status             Status            `json:"status"`
	Stage              Stage             `json:"stage,omitempty"`
	Timeout            Duration          `json:"timeout"`
	ToolTimeout        Duration          `json:"toolTimeout"`
	CreatedAt          time.Time         `json:"createdAt"`
	StartedAt          time.Time         `json:"startedAt,omitempty"`
	EndedAt            time.Time         `json:"endedAt,omitempty"`
	Result             Result            `json:"result,omitempty"`
	TraceID            string            `json:"traceId,omitempty"`
	ToolCalls          []tool.Call       `json:"toolCalls,omitempty"`
	MaxModelCalls      int               `json:"maxModelCalls,omitempty"`
	MaxToolCalls       int               `json:"maxToolCalls,omitempty"`
	ModelCallCount     int               `json:"modelCallCount,omitempty"`
	ToolCallCount      int               `json:"toolCallCount,omitempty"`
	InputTokens        int               `json:"inputTokens,omitempty"`
	OutputTokens       int               `json:"outputTokens,omitempty"`
	ToolSuccessCount   int               `json:"toolSuccessCount,omitempty"`
	ToolFailureCount   int               `json:"toolFailureCount,omitempty"`
	ToolDeniedCount    int               `json:"toolDeniedCount,omitempty"`
	ModelMetrics       []ModelCallMetric `json:"modelMetrics,omitempty"`
	ResumedFromRunID   ID                `json:"resumedFromRunId,omitempty"`
	CancelledPermanent bool              `json:"cancelledPermanent,omitempty"`
}

// IsTerminal reports whether the status can no longer transition.
func (s Status) IsTerminal() bool {
	switch s {
	case StatusSucceeded, StatusFailed, StatusCancelled, StatusTimedOut,
		StatusInterrupted, StatusBudgetExceeded:
		return true
	}
	return false
}

// RunStore persists runs. Adapters in internal/adapter/store implement it.
type RunStore interface {
	Create(Run) error
	Get(ID) (Run, error)
	List() ([]Run, error)
	ListBySession(SessionID) ([]Run, error)
	Update(Run) error
	UpdateIfNotTerminal(Run) (bool, error)
}
