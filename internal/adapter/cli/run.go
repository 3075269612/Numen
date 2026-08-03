package cli

import (
	"context"
	"time"

	"numen/internal/core/approval"
	"numen/internal/core/artifact"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

// RunService is the CLI-facing lifecycle contract.
type RunService interface {
	Start(ctx context.Context, session run.SessionID, user run.UserID, runTimeout, toolTimeout time.Duration, calls []tool.Call) (run.Run, error)
	StartWithEnablement(ctx context.Context, session run.SessionID, user run.UserID, runTimeout, toolTimeout time.Duration, enabledTools []string, calls []tool.Call) (run.Run, error)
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
}

func (a *App) Start(ctx context.Context, session, user string, runTimeout, toolTimeout time.Duration, calls []tool.Call) string {
	return a.StartWithTools(ctx, session, user, runTimeout, toolTimeout, nil, calls)
}

// StartWithTools starts a run with a run-level tool enablement list.
func (a *App) StartWithTools(ctx context.Context, session, user string, runTimeout, toolTimeout time.Duration, enabledTools []string, calls []tool.Call) string {
	r, err := a.Runs.StartWithEnablement(ctx, run.SessionID(session), run.UserID(user), runTimeout, toolTimeout, enabledTools, calls)
	if err != nil {
		Failure("invalid", "START_FAILED", err.Error())
		return ""
	}
	Success(map[string]any{
		"runId":     r.RunID,
		"sessionId": r.SessionID,
		"userId":    r.UserID,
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

func runView(r run.Run, mode string) map[string]any {
	recovery := "process-scoped"
	if mode == "file" {
		recovery = "persisted across restarts"
	}
	return map[string]any{
		"runId":       r.RunID,
		"sessionId":   r.SessionID,
		"userId":      r.UserID,
		"status":      r.Status,
		"startedAt":   r.StartedAt,
		"endedAt":     r.EndedAt,
		"result":      r.Result,
		"storageMode": mode,
		"recovery":    recovery,
		"toolCalls":   r.ToolCalls,
	}
}
