package agent

import (
	"context"
	"errors"
	"sync"
	"time"

	corectx "numen/internal/core/context"
	"numen/internal/core/run"
)

// DefaultRuntime implements AgentRuntime over one ConversationLoop.
type DefaultRuntime struct {
	Loop          *ConversationLoop
	Runs          run.RunStore
	Traces        run.TraceStore
	Sessions      corectx.SessionStore
	OnRunFinished func(run.Run)
	Now           func() time.Time

	mu     sync.Mutex
	active map[run.ID]*InterruptSignal
}

func (rt *DefaultRuntime) now() time.Time {
	if rt.Now != nil {
		return rt.Now()
	}
	return time.Now()
}

// Chat starts one agent run and executes it to a terminal state.
func (rt *DefaultRuntime) Chat(ctx context.Context, input ChatInput) (RunResult, error) {
	return rt.start(ctx, input, nil, false)
}

// Interrupt asks a running run to stop at the next safe point.
func (rt *DefaultRuntime) Interrupt(runID run.ID) error {
	return rt.signal(runID, func(s *InterruptSignal) { s.Interrupt() })
}

// Cancel asks a running run to stop permanently.
func (rt *DefaultRuntime) Cancel(runID run.ID) error {
	return rt.signal(runID, func(s *InterruptSignal) { s.Cancel() })
}

func (rt *DefaultRuntime) signal(runID run.ID, apply func(*InterruptSignal)) error {
	if _, err := rt.Runs.Get(runID); err != nil {
		return err
	}
	rt.mu.Lock()
	s := rt.active[runID]
	rt.mu.Unlock()
	if s == nil {
		return newError(CodeInterrupted, "run is not active")
	}
	apply(s)
	return nil
}

// Resume creates a new run that inherits unfinished tool calls.
func (rt *DefaultRuntime) Resume(ctx context.Context, originalID run.ID, instructions string) (RunResult, error) {
	original, err := rt.Runs.Get(originalID)
	if err != nil {
		return RunResult{}, err
	}
	if original.Status != run.StatusInterrupted || original.CancelledPermanent {
		return RunResult{}, newError(CodeResumeInvalid, "run is not resumable")
	}
	input := ChatInput{
		SessionID:    string(original.SessionID),
		UserID:       string(original.UserID),
		RoleID:       string(original.RoleID),
		Entry:        original.Entry,
		Instructions: instructions,
		Budget:       IterationBudget{MaxModelCalls: original.MaxModelCalls, MaxToolCalls: original.MaxToolCalls},
	}
	return rt.start(ctx, input, &original, true)
}

// Recover marks non-terminal runs as failed after a process restart.
func (rt *DefaultRuntime) Recover() error {
	runs, err := rt.Runs.List()
	if err != nil {
		return err
	}
	for _, r := range runs {
		if r.Status.IsTerminal() {
			continue
		}
		r.Status = run.StatusFailed
		r.Stage = run.StageFailed
		r.Result = run.Result{Kind: "crashed", Message: "run marked failed after process restart"}
		r.EndedAt = rt.now()
		if err := rt.Runs.Update(r); err != nil {
			return err
		}
		rt.trace(r, run.EventRunFailed, map[string]any{"reason": "crashed_recovered"})
	}
	return nil
}

func (rt *DefaultRuntime) start(ctx context.Context, input ChatInput, inheritFrom *run.Run, skipUser bool) (RunResult, error) {
	if input.SessionID == "" || input.UserID == "" {
		return RunResult{}, newError("SESSION_INVALID", "sessionId and userId required")
	}
	if rt.Sessions != nil {
		cur, err := rt.Sessions.Get(input.SessionID)
		if err == nil {
			if cur.UserID != input.UserID {
				return RunResult{}, newError("SESSION_OWNERSHIP", "session does not belong to request user")
			}
		} else if errors.Is(err, corectx.ErrNotFound) {
			if err := rt.Sessions.Create(corectx.Session{
				SessionID: input.SessionID,
				UserID:    input.UserID,
				CreatedAt: rt.now(),
			}); err != nil {
				return RunResult{}, err
			}
		} else {
			return RunResult{}, err
		}
	}
	runs, err := rt.Runs.ListBySession(run.SessionID(input.SessionID))
	if err != nil {
		return RunResult{}, err
	}
	for _, r := range runs {
		if !r.Status.IsTerminal() {
			return RunResult{}, newError(CodeRunActiveConflict, "session already has an active run")
		}
	}

	roleID := input.RoleID
	if roleID == "" && inheritFrom != nil {
		roleID = string(inheritFrom.RoleID)
	}
	budget := input.Budget.Normalize()
	r := run.Run{
		RunID:         run.NewRunID(),
		SessionID:     run.SessionID(input.SessionID),
		UserID:        run.UserID(input.UserID),
		RoleID:        roleID,
		Entry:         input.Entry,
		Status:        run.StatusRunning,
		Stage:         run.StageStarted,
		ToolTimeout:   run.Duration(30 * time.Second),
		CreatedAt:     rt.now(),
		StartedAt:     rt.now(),
		TraceID:       run.NewTraceID(),
		MaxModelCalls: budget.MaxModelCalls,
		MaxToolCalls:  budget.MaxToolCalls,
	}
	if inheritFrom != nil {
		r.ResumedFromRunID = inheritFrom.RunID
		r.ToolCalls = unfinishedCalls(*inheritFrom)
	}
	if err := rt.Runs.Create(r); err != nil {
		return RunResult{}, err
	}

	signal := NewInterruptSignal()
	rt.mu.Lock()
	if rt.active == nil {
		rt.active = map[run.ID]*InterruptSignal{}
	}
	rt.active[r.RunID] = signal
	rt.mu.Unlock()
	defer func() {
		rt.mu.Lock()
		delete(rt.active, r.RunID)
		rt.mu.Unlock()
	}()

	if !skipUser && rt.Sessions != nil {
		attachments := make([]corectx.Attachment, 0, len(input.Attachments))
		for _, att := range input.Attachments {
			kind := att.Kind
			if kind == "" {
				kind = "image"
			}
			attachments = append(attachments, corectx.Attachment{
				ID:        att.ID,
				Kind:      kind,
				Ref:       att.Ref,
				SizeBytes: att.SizeBytes,
				MimeType:  att.MimeType,
			})
		}
		if err := rt.Sessions.AppendMessage(input.SessionID, corectx.Message{
			ID:          "user-" + string(r.RunID),
			Role:        corectx.RoleUser,
			Content:     input.Content,
			Attachments: attachments,
			CreatedAt:   rt.now(),
		}); err != nil {
			return RunResult{}, err
		}
	}
	for _, att := range input.Attachments {
		rt.trace(r, run.EventAttachmentReceived, map[string]any{
			"id": att.ID, "mimeType": att.MimeType, "sizeBytes": att.SizeBytes, "ref": att.Ref,
		})
	}

	result, err := rt.Loop.Run(ctx, &r, signal, input)
	if rt.OnRunFinished != nil && result.Run.Status.IsTerminal() {
		rt.OnRunFinished(result.Run)
	}
	return result, err
}

func (rt *DefaultRuntime) trace(r run.Run, eventType run.EventType, payload map[string]any) {
	if rt.Traces == nil {
		return
	}
	_ = rt.Traces.Append(run.Trace{
		TraceID:   run.NewTraceID(),
		RunID:     string(r.RunID),
		SessionID: string(r.SessionID),
		UserID:    string(r.UserID),
		RoleID:    string(r.RoleID),
		Entry:     r.Entry,
		Step:      -1,
		EventType: eventType,
		Payload:   payload,
		Kind:      "lifecycle",
		Action:    string(eventType),
		Detail:    payload,
		Timestamp: rt.now(),
	})
}
