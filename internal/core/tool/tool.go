package tool

import (
	"context"
	"time"

	"numen/internal/core/entry"
)

// ErrorKind is the stable error taxonomy shared by CLI and HTTP.
type ErrorKind string

const (
	KindInvalid   ErrorKind = "invalid"
	KindDenied    ErrorKind = "denied"
	KindTimeout   ErrorKind = "timeout"
	KindCrash     ErrorKind = "crash"
	KindToolError ErrorKind = "tool_error"
	KindNotFound  ErrorKind = "not_found"
	KindConflict  ErrorKind = "conflict"
)

// Result is the structured outcome of a tool call.
type Result struct {
	Kind        string       `json:"kind"`
	Status      ResultStatus `json:"status,omitempty"`
	ErrorKind   ErrorKind    `json:"errorKind,omitempty"`
	Code        string       `json:"code,omitempty"`
	Message     string       `json:"message,omitempty"`
	TraceID     string       `json:"traceId,omitempty"`
	Data        any          `json:"data,omitempty"`
	Content     string       `json:"content,omitempty"`
	ArtifactRef string       `json:"artifactRef,omitempty"`
	StartedAt   time.Time    `json:"startedAt,omitempty"`
	FinishedAt  time.Time    `json:"finishedAt,omitempty"`
}

// ResultStatus is the canonical tool result status exposed to models.
type ResultStatus string

const (
	ResultSuccess    ResultStatus = "SUCCESS"
	ResultError      ResultStatus = "ERROR"
	ResultDenied     ResultStatus = "DENIED"
	ResultTimedOut   ResultStatus = "TIMED_OUT"
	ResultCancelled  ResultStatus = "CANCELLED"
	ResultUnfinished ResultStatus = "UNFINISHED"
)

func Success(data any) Result {
	return Result{Kind: "success", Status: ResultSuccess, Data: data}
}

func Error(kind ErrorKind, code, message string) Result {
	return Result{Kind: "error", Status: ResultError, ErrorKind: kind, Code: code, Message: message}
}

// Denied returns a structured permission-denied result.
func Denied(code, message string) Result {
	return Result{Kind: "error", Status: ResultDenied, ErrorKind: KindDenied, Code: code, Message: message}
}

// Status is the per-call lifecycle.
type Status string

const (
	CallQueued     Status = "queued"
	CallRunning    Status = "running"
	CallSucceeded  Status = "succeeded"
	CallFailed     Status = "failed"
	CallTimedOut   Status = "timed_out"
	CallCancelled  Status = "cancelled"
	CallUnfinished Status = "unfinished"
)

// Call is an independent failable unit.
type Call struct {
	CallID          string         `json:"callId"`
	ModelToolCallID string         `json:"modelToolCallId,omitempty"`
	RunID           string         `json:"runId"`
	RoleID          string         `json:"roleId,omitempty"`
	ToolName        string         `json:"name"`
	RiskLevel       RiskLevel      `json:"riskLevel,omitempty"`
	Status          Status         `json:"status"`
	Input           map[string]any `json:"input"`
	StartedAt       time.Time      `json:"startedAt,omitempty"`
	EndedAt         time.Time      `json:"endedAt,omitempty"`
	Result          Result         `json:"result"`
	TraceID         string         `json:"traceId,omitempty"`
}

// Tool is a registered executable capability.
type Tool interface {
	Name() string
	Risk() RiskLevel
	Run(ctx context.Context, input map[string]any) Result
}

// Request carries one run's tool calls into the dispatcher.
type Request struct {
	RunID        string
	SessionID    string
	UserID       string
	RoleID       string
	Entry        entry.Source
	ToolTimeout  time.Duration
	EnabledTools []string
	Calls        []Call
}

// Response carries the completed calls with structured results.
type Response struct {
	Calls []Call
	Err   error
}

// Dispatcher runs calls as independent failable units.
type Dispatcher interface {
	Dispatch(ctx context.Context, req Request) Response
}
