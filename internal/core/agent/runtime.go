package agent

import (
	"context"

	corectx "numen/internal/core/context"
	"numen/internal/core/entry"
	"numen/internal/core/run"
)

// ChatInput is the user-facing input to one agent run.
type ChatInput struct {
	SessionID    string
	UserID       string
	RoleID       string
	Entry        entry.Source
	Content      string
	Instructions string
	EnabledTools []string
	Attachments  []corectx.AttachmentInput
	Budget       IterationBudget
	EventSink    EventSink
}

// RunResult is the structured output of one agent run.
type RunResult struct {
	Run          run.Run
	FinalMessage corectx.Message
	Usage        corectx.UsageInfo
	Reliability  corectx.ReliabilitySignals
	ModelMetrics []run.ModelCallMetric
}

// AgentRuntime is the single execution entry shared by chat and SSE.
type AgentRuntime interface {
	Chat(context.Context, ChatInput) (RunResult, error)
	Interrupt(runID run.ID) error
	Cancel(runID run.ID) error
	Resume(context.Context, run.ID, string) (RunResult, error)
	Recover() error
}
