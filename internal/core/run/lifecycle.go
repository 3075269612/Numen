package run

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"numen/internal/core/approval"
	"numen/internal/core/entry"
	"numen/internal/core/tool"
)

// Service orchestrates run lifecycle and tool dispatch.
type Service struct {
	Runs          RunStore
	Traces        TraceStore
	Approvals     approval.Store
	Dispatcher    tool.Dispatcher
	OnRunFinished func(Run)
	Now           func() time.Time

	mu       sync.Mutex
	cancels  map[ID]context.CancelFunc
	requests map[ID]bool
}

func NewService(runs RunStore, traces TraceStore, approvals approval.Store, d tool.Dispatcher) *Service {
	return &Service{
		Runs:       runs,
		Traces:     traces,
		Approvals:  approvals,
		Dispatcher: d,
		Now:        time.Now,
		cancels:    map[ID]context.CancelFunc{},
		requests:   map[ID]bool{},
	}
}

// Start creates a run with full context and executes it asynchronously.
func (s *Service) Start(ctx context.Context, session SessionID, user UserID, runTimeout, toolTimeout time.Duration, calls []tool.Call) (Run, error) {
	return s.StartWithEnablement(ctx, session, user, runTimeout, toolTimeout, nil, calls)
}

// StartWithEnablement creates a run with a run-level tool enablement list.
func (s *Service) StartWithEnablement(ctx context.Context, session SessionID, user UserID, runTimeout, toolTimeout time.Duration, enabledTools []string, calls []tool.Call) (Run, error) {
	return s.StartWithIdentity(ctx, session, user, "default", runTimeout, toolTimeout, enabledTools, calls)
}

// StartWithIdentity creates a run with the full user/session/role identity.
func (s *Service) StartWithIdentity(ctx context.Context, session SessionID, user UserID, role string, runTimeout, toolTimeout time.Duration, enabledTools []string, calls []tool.Call) (Run, error) {
	return s.startWithIdentity(ctx, session, user, role, runTimeout, toolTimeout, enabledTools, calls, "")
}

// StartWithIdentityEntry creates a run with the full identity and entry source.
func (s *Service) StartWithIdentityEntry(ctx context.Context, session SessionID, user UserID, role string, runTimeout, toolTimeout time.Duration, enabledTools []string, calls []tool.Call, src entry.Source) (Run, error) {
	return s.startWithIdentity(ctx, session, user, role, runTimeout, toolTimeout, enabledTools, calls, src)
}

func (s *Service) startWithIdentity(ctx context.Context, session SessionID, user UserID, role string, runTimeout, toolTimeout time.Duration, enabledTools []string, calls []tool.Call, src entry.Source) (Run, error) {
	if session == "" || user == "" {
		return Run{}, fmt.Errorf("sessionId and userId required")
	}
	if role == "" {
		role = "default"
	}
	active, err := s.HasActiveRun(session)
	if err != nil {
		return Run{}, err
	}
	if active {
		return Run{}, fmt.Errorf("session already has an active run")
	}
	rt, tt := NormalizeTimeouts(runTimeout, toolTimeout)
	id := NewRunID()
	r := Run{
		RunID:       id,
		SessionID:   session,
		UserID:      user,
		RoleID:      role,
		Entry:       src,
		Status:      StatusPending,
		Timeout:     Duration(rt),
		ToolTimeout: Duration(tt),
		CreatedAt:   s.Now(),
		TraceID:     NewTraceID(),
		ToolCalls:   calls,
	}
	for i := range r.ToolCalls {
		r.ToolCalls[i].CallID = newID("call")
		r.ToolCalls[i].RunID = string(id)
		if r.ToolCalls[i].RiskLevel != "" {
			r.ToolCalls[i].RiskLevel = tool.NormalizeRisk(r.ToolCalls[i].RiskLevel)
		}
		r.ToolCalls[i].Status = tool.CallQueued
	}
	if err := s.Runs.Create(r); err != nil {
		return Run{}, err
	}
	if err := s.trace(r, EventRunStarted, map[string]any{}); err != nil {
		log.Printf("trace write failed runId=%s sessionId=%s error=%s", r.RunID, r.SessionID, err)
		r.Status = StatusFailed
		r.Result = Result{Kind: "failed", Message: "trace write failed: " + err.Error()}
		_ = s.Runs.Update(r)
		return Run{}, fmt.Errorf("trace write failed: %w", err)
	}
	go s.execute(context.WithoutCancel(ctx), r, rt, tt, enabledTools)
	return r, nil
}

func (s *Service) execute(ctx context.Context, r Run, rt, tt time.Duration, enabledTools []string) {
	runCtx, cancel := context.WithTimeout(ctx, rt)
	s.mu.Lock()
	s.cancels[r.RunID] = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.cancels, r.RunID)
		s.mu.Unlock()
		cancel()
	}()

	s.mu.Lock()
	cancelled := s.requests[r.RunID]
	s.mu.Unlock()

	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				cur, err := s.Runs.Get(r.RunID)
				if err == nil && cur.Status == StatusCancelled {
					cancel()
					return
				}
			}
		}
	}()

	r.Status = StatusRunning
	r.StartedAt = s.Now()
	updated, uerr := s.Runs.UpdateIfNotTerminal(r)
	if uerr != nil {
		log.Printf("run update failed runId=%s error=%s", r.RunID, uerr)
		return
	}
	if !updated {
		if cur, gerr := s.Runs.Get(r.RunID); gerr == nil && cur.Status == StatusCancelled {
			_ = s.trace(cur, EventRunFailed, map[string]any{"status": string(cur.Status)})
		}
		return
	}

	if err := s.trace(r, EventToolCallReceived, map[string]any{"count": len(r.ToolCalls)}); err != nil {
		log.Printf("trace write failed runId=%s sessionId=%s error=%s", r.RunID, r.SessionID, err)
		r.Status = StatusFailed
		r.Result = Result{Kind: "failed", Message: "trace write failed: " + err.Error()}
		_ = s.Runs.Update(r)
		return
	}

	resp := s.Dispatcher.Dispatch(runCtx, tool.Request{
		RunID:        string(r.RunID),
		SessionID:    string(r.SessionID),
		UserID:       string(r.UserID),
		RoleID:       string(r.RoleID),
		Entry:        r.Entry,
		ToolTimeout:  tt,
		EnabledTools: enabledTools,
		Calls:        r.ToolCalls,
	})
	r.ToolCalls = resp.Calls
	r.EndedAt = s.Now()

	switch {
	case resp.Err != nil:
		r.Status = StatusFailed
		r.Result = Result{Kind: "failed", Message: "tool dispatch failed: " + resp.Err.Error()}
	case cancelled || runCtx.Err() == context.Canceled:
		r.Status = StatusCancelled
		r.Result = Result{Kind: "cancelled", Message: "run cancelled by user"}
	case runCtx.Err() == context.DeadlineExceeded:
		r.Status = StatusTimedOut
		r.Result = Result{Kind: "timed_out", Message: "run exceeded timeout " + rt.String()}
	case anyCallError(resp.Calls):
		r.Status = StatusFailed
		r.Result = Result{Kind: "failed", Message: "one or more tool calls failed"}
	default:
		r.Status = StatusSucceeded
		r.Result = Result{Kind: "succeeded", Message: "run completed"}
	}
	_ = s.Runs.Update(r)
	terminal := EventFinalResponse
	if r.Status == StatusFailed || r.Status == StatusTimedOut || r.Status == StatusCancelled {
		terminal = EventRunFailed
	}
	if err := s.trace(r, terminal, map[string]any{"status": string(r.Status)}); err != nil {
		log.Printf("trace write failed runId=%s sessionId=%s error=%s", r.RunID, r.SessionID, err)
		r.Status = StatusFailed
		r.Result = Result{Kind: "failed", Message: "trace write failed: " + err.Error()}
		_ = s.Runs.Update(r)
		return
	}
	if s.OnRunFinished != nil {
		s.OnRunFinished(r)
	}
}

// Cancel stops a running run; terminal runs return unchanged (idempotent).
func (s *Service) Cancel(id ID) (Run, error) {
	r, err := s.Runs.Get(id)
	if err != nil {
		return Run{}, err
	}
	if r.Status.IsTerminal() {
		return r, nil
	}
	s.mu.Lock()
	s.requests[id] = true
	cancel := s.cancels[id]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	r.Status = StatusCancelled
	r.Result = Result{Kind: "cancelled", Message: "run cancelled by user"}
	r.EndedAt = s.Now()
	_ = s.Runs.Update(r)
	_ = s.trace(r, EventRunInterrupted, map[string]any{"reason": "cancelled"})
	return r, nil
}

// HasActiveRun reports whether the session already owns a non-terminal run.
func (s *Service) HasActiveRun(session SessionID) (bool, error) {
	runs, err := s.Runs.ListBySession(session)
	if err != nil {
		return false, err
	}
	for _, r := range runs {
		if !r.Status.IsTerminal() {
			return true, nil
		}
	}
	return false, nil
}

// Interrupt ends a non-agent run as interrupted. Agent runs are interrupted
// through their runtime signal so the conversation loop can stop at a safe point.
func (s *Service) Interrupt(id ID) (Run, error) {
	r, err := s.Runs.Get(id)
	if err != nil {
		return Run{}, err
	}
	if r.Status.IsTerminal() {
		return r, nil
	}
	r.Status = StatusInterrupted
	r.Stage = StageInterrupted
	r.Result = Result{Kind: "interrupted", Message: "run interrupted by user"}
	r.EndedAt = s.Now()
	_ = s.Runs.Update(r)
	_ = s.trace(r, EventRunInterrupted, map[string]any{"reason": "interrupted"})
	return r, nil
}

// CancelPermanent ends a non-agent run as interrupted and marks it non-resumable.
func (s *Service) CancelPermanent(id ID) (Run, error) {
	r, err := s.Interrupt(id)
	if err != nil {
		return Run{}, err
	}
	if r.Status == StatusInterrupted && !r.EndedAt.IsZero() {
		r.CancelledPermanent = true
		_ = s.Runs.Update(r)
	}
	return r, nil
}

// Recover marks non-terminal runs as failed after a crash or restart.
func (s *Service) Recover() error {
	runs, err := s.Runs.List()
	if err != nil {
		return err
	}
	for _, r := range runs {
		if r.Status.IsTerminal() {
			continue
		}
		r.Status = StatusFailed
		r.Stage = StageFailed
		r.Result = Result{Kind: "crashed", Message: "run marked failed after process restart"}
		r.EndedAt = s.Now()
		if err := s.Runs.Update(r); err != nil {
			return err
		}
		_ = s.trace(r, EventRunFailed, map[string]any{"reason": "crashed_recovered"})
	}
	return nil
}

// Status returns the current run state.
func (s *Service) Status(id ID) (Run, error) {
	return s.Runs.Get(id)
}

// List returns all known runs.
func (s *Service) List() ([]Run, error) {
	return s.Runs.List()
}

func (s *Service) trace(r Run, eventType EventType, payload map[string]any) error {
	if s.Traces == nil {
		return nil
	}
	return s.Traces.Append(Trace{
		TraceID:   NewTraceID(),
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
		Timestamp: s.Now(),
	})
}

func anyCallError(calls []tool.Call) bool {
	for _, c := range calls {
		if c.Result.Kind == "error" {
			return true
		}
	}
	return false
}
