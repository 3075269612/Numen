package agent

import (
	"context"
	"fmt"
	"sync"
	"time"

	corectx "numen/internal/core/context"
	"numen/internal/core/memory"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

// ConversationLoop is the single agent execution loop shared by plain chat and
// SSE streams. It advances the run lifecycle, enforces budgets, dispatches tools,
// persists messages, and emits stream events when an EventSink is provided.
type ConversationLoop struct {
	Model        corectx.ModelClient
	Prompt       corectx.PromptBuilder
	Dispatcher   tool.Dispatcher
	Sessions     corectx.SessionStore
	Runs         run.RunStore
	Traces       run.TraceStore
	Checkpoints  corectx.ContextCheckpointStore
	Compressor   corectx.ContextCompressor
	Policy       corectx.CompressionPolicy
	MemoryWriter memory.SerializedMemoryWriter
	Now          func() time.Time
}

func (l *ConversationLoop) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

// Run executes one run to a terminal state.
func (l *ConversationLoop) Run(ctx context.Context, r *run.Run, signal *InterruptSignal, input ChatInput) (RunResult, error) {
	if input.EventSink != nil {
		input.EventSink = newEventSinkGuard(input.EventSink, func(err error) {
			l.trace(r, "lifecycle", "stream_client_disconnected", map[string]any{"error": err.Error()})
		})
	}
	l.setStage(r, run.StageStarted)
	_ = l.emit(ctx, input, r, EventStart, map[string]any{"runId": r.RunID, "sessionId": r.SessionID})

	history, err := l.Sessions.LoadMessages(string(r.SessionID))
	if err != nil {
		return l.fail(ctx, input, r, err)
	}

	var totalInput, totalOutput int
	lastInputTokens := 0

	for {
		if signal.IsInterrupted() {
			return l.finishInterrupted(ctx, input, r, signal)
		}
		if r.ModelCallCount >= r.MaxModelCalls {
			return l.finishBudget(ctx, input, r, "model")
		}

		l.setStage(r, run.StagePromptBuilt)
		promptRes, err := l.Prompt.Build(corectx.PromptBuildRequest{
			Sources:               corectx.PromptSources{},
			History:               history,
			TemporaryInstructions: input.Instructions,
		})
		if err != nil {
			return l.fail(ctx, input, r, err)
		}
		l.trace(r, "lifecycle", "prompt_built", map[string]any{"tokenEstimate": promptRes.TokenEstimate})

		if signal.IsInterrupted() {
			return l.finishInterrupted(ctx, input, r, signal)
		}

		l.setStage(r, run.StageModelRequested)
		l.trace(r, "lifecycle", "model_requested", map[string]any{"modelCallCount": r.ModelCallCount})

		var resp corectx.ChatResponse
		if input.EventSink != nil {
			resp, err = l.Model.Stream(ctx, corectx.ChatRequest{
				Messages: promptRes.Messages,
				Stream:   true,
			}, func(d corectx.StreamDelta) error {
				if signal.IsInterrupted() {
					return fmt.Errorf("interrupted")
				}
				return l.emit(ctx, input, r, EventTextDelta, map[string]any{"text": d.Text})
			})
		} else {
			resp, err = l.Model.Chat(ctx, corectx.ChatRequest{Messages: promptRes.Messages})
		}
		if err != nil {
			if signal.IsInterrupted() {
				return l.finishInterrupted(ctx, input, r, signal)
			}
			return l.fail(ctx, input, r, err)
		}

		r.ModelCallCount++
		l.setStage(r, run.StageModelResponded)
		totalInput += resp.Usage.InputTokens
		totalOutput += resp.Usage.OutputTokens
		if resp.Usage.InputTokens > 0 {
			lastInputTokens = resp.Usage.InputTokens
		}
		l.trace(r, "lifecycle", "model_responded", map[string]any{
			"inputTokens":  resp.Usage.InputTokens,
			"outputTokens": resp.Usage.OutputTokens,
			"toolCalls":    len(resp.ToolCalls),
		})

		if len(resp.ToolCalls) > 0 {
			l.setStage(r, run.StageToolCallReceived)
			l.trace(r, "lifecycle", "tool_call_received", map[string]any{"count": len(resp.ToolCalls)})
			for _, tc := range resp.ToolCalls {
				_ = l.emit(ctx, input, r, EventToolCall, map[string]any{
					"id": tc.ID, "name": tc.Name, "arguments": tc.Arguments,
				})
			}

			if r.ToolCallCount+len(resp.ToolCalls) > r.MaxToolCalls {
				return l.finishBudget(ctx, input, r, "tool")
			}

			calls := make([]tool.Call, 0, len(resp.ToolCalls))
			for _, tc := range resp.ToolCalls {
				calls = append(calls, tool.Call{
					CallID:   newCallID(),
					RunID:    string(r.RunID),
					ToolName: tc.Name,
					Status:   tool.CallQueued,
					Input:    tc.Arguments,
				})
			}

			assistantMsg := corectx.Message{
				ID:        fmt.Sprintf("assistant-%s-%d", r.RunID, r.ModelCallCount),
				Role:      corectx.RoleAssistant,
				Content:   "",
				ToolCalls: resp.ToolCalls,
				CreatedAt: l.now(),
			}
			if err := l.Sessions.AppendMessage(string(r.SessionID), assistantMsg); err != nil {
				return l.fail(ctx, input, r, err)
			}
			history = append(history, assistantMsg)

			if signal.IsInterrupted() {
				for i := range calls {
					calls[i].Status = tool.CallUnfinished
				}
				r.ToolCalls = append(r.ToolCalls, calls...)
				l.update(r)
				return l.finishInterrupted(ctx, input, r, signal)
			}

			l.setStage(r, run.StageToolExecutionStarted)
			l.trace(r, "tool", "tool_execution_started", map[string]any{"count": len(calls)})
			dispatched := l.Dispatcher.Dispatch(ctx, tool.Request{
				RunID:        string(r.RunID),
				SessionID:    string(r.SessionID),
				UserID:       string(r.UserID),
				ToolTimeout:  r.ToolTimeout.Std(),
				EnabledTools: input.EnabledTools,
				Calls:        calls,
			})
			r.ToolCallCount += len(dispatched.Calls)
			r.ToolCalls = append(r.ToolCalls, dispatched.Calls...)
			l.setStage(r, run.StageToolExecutionFinished)
			l.trace(r, "tool", "tool_execution_finished", map[string]any{"count": len(dispatched.Calls)})

			for _, c := range dispatched.Calls {
				_ = l.emit(ctx, input, r, EventToolResult, map[string]any{
					"callId": c.CallID, "toolName": c.ToolName, "status": c.Result.Status,
					"content": c.Result.Content, "code": c.Result.Code,
				})
				if c.Result.Status == tool.ResultDenied {
					l.setStage(r, run.StagePermissionDenied)
					l.trace(r, "permission", "permission_denied", map[string]any{
						"tool": c.ToolName, "callId": c.CallID, "message": c.Result.Message,
					})
				}
				content := c.Result.Content
				if content == "" {
					content = c.Result.Message
				}
				toolMsg := corectx.Message{
					ID:         fmt.Sprintf("tool-%s-%s", r.RunID, c.CallID),
					Role:       corectx.RoleTool,
					ToolCallID: c.CallID,
					Content:    content,
					CreatedAt:  l.now(),
				}
				if err := l.Sessions.AppendMessage(string(r.SessionID), toolMsg); err != nil {
					return l.fail(ctx, input, r, err)
				}
				history = append(history, toolMsg)
			}
			continue
		}

		if l.Compressor != nil && l.Compressor.ShouldCompress(
			corectx.UsageInfo{InputTokens: lastInputTokens},
			l.Policy,
		) {
			if res, cerr := l.Compressor.Compress(
				ctx,
				history,
				string(r.SessionID),
				string(r.UserID),
				"default",
				l.Policy,
				l.Model,
				l.MemoryWriter,
				l.Checkpoints,
			); cerr == nil && res.Compressed {
				l.setStage(r, run.StageContextCompressed)
				l.trace(r, "context", "context_compressed", map[string]any{
					"checkpointId": checkpointID(res.Checkpoint),
				})
			}
		}

		finalMsg := corectx.Message{
			ID:        fmt.Sprintf("assistant-%s-final", r.RunID),
			Role:      corectx.RoleAssistant,
			Content:   resp.Content,
			CreatedAt: l.now(),
		}
		if err := l.Sessions.AppendMessage(string(r.SessionID), finalMsg); err != nil {
			return l.fail(ctx, input, r, err)
		}
		if err := l.Sessions.UpdateLastMessageAt(string(r.SessionID)); err != nil {
			return l.fail(ctx, input, r, err)
		}
		l.setStage(r, run.StageSessionPersisted)
		l.trace(r, "lifecycle", "session_persisted", nil)

		r.Status = run.StatusSucceeded
		r.Result = run.Result{Kind: "succeeded", Message: "run completed"}
		r.EndedAt = l.now()
		l.setStage(r, run.StageFinalResponse)
		l.trace(r, "lifecycle", "final_response", map[string]any{"contentLength": len(resp.Content)})
		_ = l.emit(ctx, input, r, EventDone, map[string]any{
			"runId": r.RunID, "status": r.Status, "result": r.Result,
		})

		return RunResult{
			Run:          *r,
			FinalMessage: finalMsg,
			Usage:        corectx.UsageInfo{InputTokens: totalInput, OutputTokens: totalOutput},
		}, nil
	}
}

func (l *ConversationLoop) finishInterrupted(ctx context.Context, input ChatInput, r *run.Run, signal *InterruptSignal) (RunResult, error) {
	r.Status = run.StatusInterrupted
	r.Stage = run.StageInterrupted
	r.Result = run.Result{Kind: "interrupted", Message: "run interrupted by user"}
	r.EndedAt = l.now()
	l.update(r)
	l.trace(r, "lifecycle", "run_interrupted", map[string]any{"mode": signal.Mode()})
	reason := "interrupted"
	if signal.Mode() == InterruptModeCancel {
		reason = "canceled"
		r.CancelledPermanent = true
		l.update(r)
	}
	_ = l.emit(ctx, input, r, EventError, map[string]any{
		"code": CodeInterrupted, "reason": reason, "runId": r.RunID,
	})
	return RunResult{Run: *r}, nil
}

func (l *ConversationLoop) finishBudget(ctx context.Context, input ChatInput, r *run.Run, kind string) (RunResult, error) {
	r.Status = run.StatusBudgetExceeded
	r.Stage = run.StageBudgetExceeded
	r.Result = run.Result{Kind: "budget_exceeded", Message: "iteration budget exceeded: " + kind + " calls"}
	r.EndedAt = l.now()
	l.update(r)
	l.trace(r, "lifecycle", "budget_exceeded", map[string]any{"kind": kind})
	_ = l.emit(ctx, input, r, EventError, map[string]any{
		"code": CodeBudgetExceeded, "reason": "budget_exceeded", "kind": kind,
	})
	return RunResult{Run: *r}, nil
}

func (l *ConversationLoop) fail(ctx context.Context, input ChatInput, r *run.Run, err error) (RunResult, error) {
	r.Status = run.StatusFailed
	r.Stage = run.StageFailed
	r.Result = run.Result{Kind: "failed", Message: err.Error()}
	r.EndedAt = l.now()
	l.update(r)
	l.trace(r, "lifecycle", "run_failed", map[string]any{"error": err.Error()})
	_ = l.emit(ctx, input, r, EventError, map[string]any{
		"code": CodeModelCallFailed, "reason": "failed", "message": err.Error(),
	})
	return RunResult{Run: *r}, nil
}

func (l *ConversationLoop) setStage(r *run.Run, stage run.Stage) {
	r.Stage = stage
	l.update(r)
}

func (l *ConversationLoop) update(r *run.Run) {
	if l.Runs != nil {
		_ = l.Runs.Update(*r)
	}
}

func (l *ConversationLoop) trace(r *run.Run, kind, action string, detail map[string]any) {
	if l.Traces == nil {
		return
	}
	_ = l.Traces.Append(run.Trace{
		TraceID:   run.NewTraceID(),
		RunID:     string(r.RunID),
		SessionID: string(r.SessionID),
		UserID:    string(r.UserID),
		Kind:      kind,
		Action:    action,
		Detail:    detail,
		Timestamp: l.now(),
	})
}

func (l *ConversationLoop) emit(ctx context.Context, input ChatInput, r *run.Run, eventType EventType, payload map[string]any) error {
	if input.EventSink == nil {
		return nil
	}
	return input.EventSink.Emit(ctx, StreamEvent{
		Type:      eventType,
		RunID:     string(r.RunID),
		SessionID: string(r.SessionID),
		Payload:   payload,
	})
}

func newCallID() string {
	return fmt.Sprintf("call_%s", run.NewTraceID())
}

func checkpointID(cp *corectx.ContextCheckpoint) string {
	if cp == nil {
		return ""
	}
	return cp.CheckpointID
}

// eventSinkGuard stops pushing after the first sink error and records it once.
// The run continues per the SSE disconnect policy.
type eventSinkGuard struct {
	sink  EventSink
	onErr func(error)
	mu    sync.Mutex
	stop  bool
}

func newEventSinkGuard(sink EventSink, onErr func(error)) *eventSinkGuard {
	return &eventSinkGuard{sink: sink, onErr: onErr}
}

func (g *eventSinkGuard) Emit(ctx context.Context, ev StreamEvent) error {
	g.mu.Lock()
	stop := g.stop
	g.mu.Unlock()
	if stop {
		return nil
	}
	err := g.sink.Emit(ctx, ev)
	if err == nil {
		return nil
	}
	g.mu.Lock()
	if !g.stop {
		g.stop = true
		if g.onErr != nil {
			g.onErr(err)
		}
	}
	g.mu.Unlock()
	return nil
}
