package eval

import "time"

// ToolCallObservation is one observed tool invocation inside an agent run.
type ToolCallObservation struct {
	CallID       string         `json:"callId"`
	ToolName     string         `json:"toolName"`
	Arguments    map[string]any `json:"arguments,omitempty"`
	Status       string         `json:"status"`
	ErrorMessage string         `json:"errorMessage,omitempty"`
	StartedAt    time.Time      `json:"startedAt,omitempty"`
	FinishedAt   time.Time      `json:"finishedAt,omitempty"`
}

// ReviewObservation describes whether a background review was triggered and
// what it produced. Trigger correctness is judged independently of review quality.
type ReviewObservation struct {
	Triggered    bool   `json:"triggered"`
	ReviewID     string `json:"reviewId,omitempty"`
	Status       string `json:"status,omitempty"`
	MemoryWrites int    `json:"memoryWrites"`
	SkillWrites  int    `json:"skillWrites"`
}

// TraceEvent is a minimal public trace record observed by the eval client.
type TraceEvent struct {
	EventType string         `json:"eventType"`
	Payload   map[string]any `json:"payload,omitempty"`
	Timestamp time.Time      `json:"timestamp"`
}

// RunOutcome is the black-box observation of one agent run and the input to
// every metric calculation.
type RunOutcome struct {
	CaseID             string                   `json:"caseId"`
	SessionID          string                   `json:"sessionId"`
	RunID              string                   `json:"runId"`
	Status             string                   `json:"status"`
	FinalContent       string                   `json:"finalContent"`
	ToolCalls          []ToolCallObservation    `json:"toolCalls,omitempty"`
	Review             *ReviewObservation       `json:"review,omitempty"`
	InputTokens        int                      `json:"inputTokens"`
	OutputTokens       int                      `json:"outputTokens"`
	FirstTokenLatency  *int64                   `json:"firstTokenLatencyMs,omitempty"`
	TotalLatencyMs     int64                    `json:"totalLatencyMs"`
	Traces             []TraceEvent             `json:"traces,omitempty"`
	Error              string                   `json:"error,omitempty"`
}

// Ok reports whether the run reached the normal terminal state.
func (o RunOutcome) Ok() bool {
	return o.Status == "succeeded"
}

// CalledTool reports whether the run invoked the named tool.
func (o RunOutcome) CalledTool(name string) bool {
	for _, tc := range o.ToolCalls {
		if tc.ToolName == name {
			return true
		}
	}
	return false
}

// CalledAnyTool reports whether the run emitted any tool call. Permission
// denials count as attempted tool calls for no-tool scoring.
func (o RunOutcome) CalledAnyTool() bool {
	return len(o.ToolCalls) > 0
}

// ToolNames returns the ordered names of observed tool calls.
func (o RunOutcome) ToolNames() []string {
	out := make([]string, 0, len(o.ToolCalls))
	for _, tc := range o.ToolCalls {
		out = append(out, tc.ToolName)
	}
	return out
}
