package cli

import (
	"context"
	"errors"
	"time"

	"numen/internal/core/agent"
	"numen/internal/core/approval"
	"numen/internal/core/artifact"
	corectx "numen/internal/core/context"
	"numen/internal/core/entry"
	"numen/internal/core/memory"
	"numen/internal/core/persona"
	"numen/internal/core/run"
	"numen/internal/core/skill"
	"numen/internal/core/tool"
)

// RunService is the CLI-facing lifecycle contract.
type RunService interface {
	Start(ctx context.Context, session run.SessionID, user run.UserID, runTimeout, toolTimeout time.Duration, calls []tool.Call) (run.Run, error)
	StartWithEnablement(ctx context.Context, session run.SessionID, user run.UserID, runTimeout, toolTimeout time.Duration, enabledTools []string, calls []tool.Call) (run.Run, error)
	StartWithIdentity(ctx context.Context, session run.SessionID, user run.UserID, role string, runTimeout, toolTimeout time.Duration, enabledTools []string, calls []tool.Call) (run.Run, error)
	StartWithIdentityEntry(ctx context.Context, session run.SessionID, user run.UserID, role string, runTimeout, toolTimeout time.Duration, enabledTools []string, calls []tool.Call, src entry.Source) (run.Run, error)
	Status(id run.ID) (run.Run, error)
	Cancel(id run.ID) (run.Run, error)
	List() ([]run.Run, error)
}

// App bundles the stores needed by CLI commands.
type App struct {
	Runs       RunService
	Traces     run.TraceStore
	Approvals  approval.Store
	Executions tool.ToolExecutionStore
	Artifacts  artifact.Store
	Registry   *tool.Registry
	Enablement *tool.Enablement
	Mode       string

	Sessions      corectx.SessionStore
	Checkpoints   corectx.ContextCheckpointStore
	Memories      memory.MemoryStore
	HybridSearch  memory.HybridSearch
	MemoryWriter  memory.SerializedMemoryWriter
	Skills        skill.SkillStore
	Reviews       skill.ReviewStore
	PromptBuilder corectx.PromptBuilder
	Compressor    corectx.ContextCompressor
	ModelClient   corectx.ModelClient
	Personas      *persona.Service
	Runtime       agent.AgentRuntime
	Applier       skill.ExperienceApplier
}

func (a *App) Start(ctx context.Context, session, user string, runTimeout, toolTimeout time.Duration, calls []tool.Call) string {
	return a.StartWithTools(ctx, session, user, runTimeout, toolTimeout, nil, calls)
}

func (a *App) trace(kind, action string, detail map[string]any) {
	if a.Traces == nil {
		return
	}
	_ = a.Traces.Append(run.Trace{
		TraceID: run.NewTraceID(), Kind: kind, Action: action,
		Detail: detail, Timestamp: time.Now(),
	})
}

// StartWithTools starts a run with a run-level tool enablement list.
func (a *App) StartWithTools(ctx context.Context, session, user string, runTimeout, toolTimeout time.Duration, enabledTools []string, calls []tool.Call) string {
	return a.StartWithToolsAndRole(ctx, session, user, "default", runTimeout, toolTimeout, enabledTools, calls)
}

// StartWithToolsAndRole starts a run with the full identity triple.
func (a *App) StartWithToolsAndRole(ctx context.Context, session, user, role string, runTimeout, toolTimeout time.Duration, enabledTools []string, calls []tool.Call) string {
	if a.Sessions != nil {
		cur, err := a.Sessions.Get(session)
		switch {
		case err == nil:
			if cur.UserID != user {
				Failure("denied", "SESSION_OWNERSHIP", "session does not belong to request user")
				return ""
			}
		case errors.Is(err, corectx.ErrNotFound):
			if cerr := a.Sessions.Create(corectx.Session{SessionID: session, UserID: user, CreatedAt: time.Now()}); cerr != nil {
				Failure("invalid", "SESSION_CREATE_FAILED", cerr.Error())
				return ""
			}
		default:
			Failure("invalid", "SESSION_LOOKUP_FAILED", err.Error())
			return ""
		}
	}
	r, err := a.Runs.StartWithIdentityEntry(ctx, run.SessionID(session), run.UserID(user), role, runTimeout, toolTimeout, enabledTools, calls, entry.SourceCLI)
	if err != nil {
		Failure("invalid", "START_FAILED", err.Error())
		return ""
	}
	Success(map[string]any{
		"runId":     r.RunID,
		"sessionId": r.SessionID,
		"userId":    r.UserID,
		"roleId":    r.RoleID,
		"status":    r.Status,
	})
	return string(r.RunID)
}

// Wait blocks until the run reaches a terminal state or the window expires.
func (a *App) Wait(ctx context.Context, id string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		r, err := a.Runs.Status(run.ID(id))
		if err == nil && r.Status.IsTerminal() {
			Success(runView(r, a.Mode))
			return
		}
		select {
		case <-ctx.Done():
			Failure("invalid", "WAIT_CANCELLED", "wait interrupted")
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
	Failure("timeout", "WAIT_TIMEOUT", "run did not finish within wait window; use numen run status <runId>")
}

func (a *App) Status(id string) {
	r, err := a.Runs.Status(run.ID(id))
	if err != nil {
		Failure("not_found", "RUN_NOT_FOUND", err.Error())
		return
	}
	Success(runView(r, a.Mode))
}

func (a *App) Cancel(id string) {
	r, err := a.Runs.Cancel(run.ID(id))
	if err != nil {
		Failure("not_found", "RUN_NOT_FOUND", err.Error())
		return
	}
	Success(runView(r, a.Mode))
}

// InterruptRun asks the agent runtime to stop at the next safe point.
func (a *App) InterruptRun(id string) {
	if a.Runtime != nil {
		if err := a.Runtime.Interrupt(run.ID(id)); err == nil {
			if r, serr := a.Runs.Status(run.ID(id)); serr == nil {
				Success(runView(r, a.Mode))
				return
			}
		}
	}
	a.Cancel(id)
}

// CancelRun permanently cancels an agent run or falls back to legacy cancel.
func (a *App) CancelRun(id string) {
	if a.Runtime != nil {
		if err := a.Runtime.Cancel(run.ID(id)); err == nil {
			if r, serr := a.Runs.Status(run.ID(id)); serr == nil {
				Success(runView(r, a.Mode))
				return
			}
		}
	}
	a.Cancel(id)
}

// ResumeRun creates a new run that inherits unfinished tool calls.
func (a *App) ResumeRun(id, instructions string) {
	if a.Runtime == nil {
		Failure("invalid", "NOT_CONFIGURED", "agent runtime not configured")
		return
	}
	res, err := a.Runtime.Resume(context.Background(), run.ID(id), instructions)
	if err != nil {
		var ae *agent.Error
		if errors.As(err, &ae) {
			Failure("conflict", ae.Code, ae.Message)
			return
		}
		Failure("invalid", "RESUME_FAILED", err.Error())
		return
	}
	Success(runView(res.Run, a.Mode))
}

func runView(r run.Run, mode string) map[string]any {
	recovery := "process-scoped"
	if mode == "file" {
		recovery = "persisted across restarts"
	}
	return map[string]any{
		"runId":            r.RunID,
		"sessionId":        r.SessionID,
		"userId":           r.UserID,
		"roleId":           r.RoleID,
		"status":           r.Status,
		"startedAt":        r.StartedAt,
		"endedAt":          r.EndedAt,
		"result":           r.Result,
		"stage":            r.Stage,
		"modelCallCount":   r.ModelCallCount,
		"toolCallCount":    r.ToolCallCount,
		"maxModelCalls":    r.MaxModelCalls,
		"maxToolCalls":     r.MaxToolCalls,
		"resumedFromRunId": r.ResumedFromRunID,
		"modelMetrics":     r.ModelMetrics,
		"storageMode":      mode,
		"recovery":         recovery,
		"toolCalls":        r.ToolCalls,
	}
}
