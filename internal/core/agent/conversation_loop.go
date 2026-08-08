package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	corectx "numen/internal/core/context"
	"numen/internal/core/entry"
	"numen/internal/core/memory"
	"numen/internal/core/persona"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

// ToolCatalog exposes tool definitions visible to the current run context.
type ToolCatalog interface {
	VisibleDefinitions(userID, sessionID, runID string, runList []string, enable *tool.Enablement) []tool.Definition
}

// ConversationLoop is the single agent execution loop shared by plain chat and
// SSE streams. It advances the run lifecycle, enforces budgets, dispatches tools,
// persists messages, and emits stream events when an EventSink is provided.
type ConversationLoop struct {
	Model        corectx.ModelClient
	Prompt       corectx.PromptBuilder
	Personas     persona.Resolver
	Dispatcher   tool.Dispatcher
	Tools        ToolCatalog
	Enablement   *tool.Enablement
	Sessions     corectx.SessionStore
	Runs         run.RunStore
	Traces       run.TraceStore
	Executions   tool.ToolExecutionStore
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
			_, _ = l.recordTrace(r, run.EventStreamClientDisconnected, map[string]any{"error": err.Error()})
		})
	}
	l.setStage(r, run.StageStarted)
	_ = l.emit(ctx, input, r, EventStart, map[string]any{"runId": r.RunID, "sessionId": r.SessionID})
	if err := l.trace(ctx, input, r, run.EventRunStarted, map[string]any{}); err != nil {
		return l.fail(ctx, input, r, err)
	}

	history, err := l.Sessions.LoadMessages(string(r.SessionID))
	if err != nil {
		return l.fail(ctx, input, r, err)
	}
	history = attachCurrentImages(history, input.Attachments)

	sources := corectx.PromptSources{}
	if l.Personas != nil {
		sources, _, err = l.Personas.Resolve(string(r.UserID), string(r.RoleID))
		if err != nil {
			return l.fail(ctx, input, r, err)
		}
		if err := l.trace(ctx, input, r, run.EventPersonaResolved, map[string]any{
			"roleCardId": sources.RoleCardID,
			"styleIds":   sources.StyleIDs,
			"fallback":   sources.Fallback,
		}); err != nil {
			return l.fail(ctx, input, r, err)
		}
	}

	var totalInput, totalOutput int
	var toolSuccess, toolFailure, toolDenied int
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
			Sources:               sources,
			History:               history,
			TemporaryInstructions: input.Instructions,
		})
		if err != nil {
			return l.fail(ctx, input, r, err)
		}
		if err := l.trace(ctx, input, r, run.EventPromptBuilt, map[string]any{
			"tokenEstimate": promptRes.TokenEstimate,
			"roleCardId":    sources.RoleCardID,
			"styleIds":      sources.StyleIDs,
			"fallback":      sources.Fallback,
		}); err != nil {
			return l.fail(ctx, input, r, err)
		}

		if signal.IsInterrupted() {
			return l.finishInterrupted(ctx, input, r, signal)
		}

		l.setStage(r, run.StageModelRequested)
		modelTools := l.visibleTools(r, input)
		if err := l.trace(ctx, input, r, run.EventModelRequested, map[string]any{
			"modelCallCount": r.ModelCallCount,
			"toolCount":      len(modelTools),
		}); err != nil {
			return l.fail(ctx, input, r, err)
		}
		modelStartedAt := l.now()
		var firstTokenAt time.Time

		var resp corectx.ChatResponse
		if input.EventSink != nil {
			resp, err = l.Model.Stream(ctx, corectx.ChatRequest{
				Messages: promptRes.Messages,
				Tools:    modelTools,
				Stream:   true,
			}, func(d corectx.StreamDelta) error {
				if firstTokenAt.IsZero() {
					firstTokenAt = l.now()
				}
				if signal.IsInterrupted() {
					return fmt.Errorf("interrupted")
				}
				return l.emit(ctx, input, r, EventTextDelta, map[string]any{"text": d.Text})
			})
		} else {
			resp, err = l.Model.Chat(ctx, corectx.ChatRequest{Messages: promptRes.Messages, Tools: modelTools})
		}
		if err != nil {
			if signal.IsInterrupted() {
				return l.finishInterrupted(ctx, input, r, signal)
			}
			failedLatency := l.now().Sub(modelStartedAt)
			r.ModelMetrics = append(r.ModelMetrics, run.ModelCallMetric{
				TotalLatency: run.Duration(failedLatency),
				Error:        err.Error(),
			})
			_ = l.trace(ctx, input, r, run.EventModelFailed, map[string]any{
				"error":          err.Error(),
				"modelCallCount": r.ModelCallCount,
				"totalLatencyMs": failedLatency.Milliseconds(),
			})
			return l.fail(ctx, input, r, err)
		}

		r.ModelCallCount++
		r.InputTokens = totalInput
		r.OutputTokens = totalOutput
		l.setStage(r, run.StageModelResponded)
		totalInput += resp.Usage.InputTokens
		totalOutput += resp.Usage.OutputTokens
		if resp.Usage.InputTokens > 0 {
			lastInputTokens = resp.Usage.InputTokens
		}
		totalLatency := l.now().Sub(modelStartedAt)
		firstLatency := totalLatency
		if !firstTokenAt.IsZero() {
			firstLatency = firstTokenAt.Sub(modelStartedAt)
		}
		r.ModelMetrics = append(r.ModelMetrics, run.ModelCallMetric{
			InputTokens:       resp.Usage.InputTokens,
			OutputTokens:      resp.Usage.OutputTokens,
			FirstTokenLatency: run.Duration(firstLatency),
			TotalLatency:      run.Duration(totalLatency),
			FinishReason:      resp.FinishReason,
		})
		if err := l.trace(ctx, input, r, run.EventModelResponded, map[string]any{
			"inputTokens":         resp.Usage.InputTokens,
			"outputTokens":        resp.Usage.OutputTokens,
			"toolCalls":           len(resp.ToolCalls),
			"firstTokenLatencyMs": firstLatency.Milliseconds(),
			"totalLatencyMs":      totalLatency.Milliseconds(),
		}); err != nil {
			return l.fail(ctx, input, r, err)
		}

		if len(resp.ToolCalls) > 0 {
			l.setStage(r, run.StageToolCallReceived)
			if invalid := validateToolCalls(resp.ToolCalls); invalid != nil {
				_ = l.trace(ctx, input, r, run.EventToolCallParsed, map[string]any{"valid": false, "error": invalid.Error()})
				return l.fail(ctx, input, r, invalid)
			}
			if err := l.trace(ctx, input, r, run.EventToolCallParsed, map[string]any{"count": len(resp.ToolCalls)}); err != nil {
				return l.fail(ctx, input, r, err)
			}
			if err := l.trace(ctx, input, r, run.EventToolCallReceived, map[string]any{"count": len(resp.ToolCalls)}); err != nil {
				return l.fail(ctx, input, r, err)
			}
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
					CallID:          newCallID(),
					ModelToolCallID: tc.ID,
					RunID:           string(r.RunID),
					ToolName:        tc.Name,
					Status:          tool.CallQueued,
					Input:           tc.Arguments,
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
				if err := l.recordUnfinishedExecutions(string(r.RunID), string(r.SessionID), string(r.UserID), string(r.RoleID), input.Entry, calls); err != nil {
					return l.fail(ctx, input, r, err)
				}
				r.ToolCalls = append(r.ToolCalls, calls...)
				l.update(r)
				return l.finishInterrupted(ctx, input, r, signal)
			}

			l.setStage(r, run.StageToolExecutionStarted)
			dispatched := l.Dispatcher.Dispatch(ctx, tool.Request{
				RunID:        string(r.RunID),
				SessionID:    string(r.SessionID),
				UserID:       string(r.UserID),
				RoleID:       string(r.RoleID),
				Entry:        input.Entry,
				ToolTimeout:  r.ToolTimeout.Std(),
				EnabledTools: input.EnabledTools,
				Calls:        calls,
			})
			if dispatched.Err != nil {
				return l.fail(ctx, input, r, fmt.Errorf("tool dispatch failed: %w", dispatched.Err))
			}
			r.ToolCallCount += len(dispatched.Calls)
			r.ToolCalls = append(r.ToolCalls, dispatched.Calls...)
			l.setStage(r, run.StageToolExecutionFinished)

			for _, c := range dispatched.Calls {
				switch c.Result.Status {
				case tool.ResultSuccess:
					toolSuccess++
					r.ToolSuccessCount++
				case tool.ResultDenied:
					toolDenied++
					r.ToolDeniedCount++
				default:
					toolFailure++
					r.ToolFailureCount++
				}
				_ = l.emit(ctx, input, r, EventToolResult, map[string]any{
					"callId": c.CallID, "toolName": c.ToolName, "status": c.Result.Status,
					"content": c.Result.Content, "code": c.Result.Code,
				})
				content := c.Result.Content
				if content == "" {
					content = c.Result.Message
				}
				toolMsg := corectx.Message{
					ID:         fmt.Sprintf("tool-%s-%s", r.RunID, c.CallID),
					Role:       corectx.RoleTool,
					ToolCallID: toolMessageCallID(c),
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
				if err := l.trace(ctx, input, r, run.EventContextCompressed, map[string]any{
					"checkpointId": checkpointID(res.Checkpoint),
				}); err != nil {
					return l.fail(ctx, input, r, err)
				}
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
		if err := l.trace(ctx, input, r, run.EventSessionPersisted, nil); err != nil {
			return l.fail(ctx, input, r, err)
		}

		r.Status = run.StatusSucceeded
		r.Result = run.Result{Kind: "succeeded", Message: "run completed"}
		r.EndedAt = l.now()
		l.setStage(r, run.StageFinalResponse)
		usage := corectx.UsageInfo{InputTokens: totalInput, OutputTokens: totalOutput}
		r.InputTokens = totalInput
		r.OutputTokens = totalOutput
		reliability := corectx.ReliabilitySignals{
			ModelCallCount:   r.ModelCallCount,
			ToolSuccessCount: toolSuccess,
			ToolFailureCount: toolFailure,
			ToolDeniedCount:  toolDenied,
			RunDuration:      corectx.Duration(l.runDuration(r)),
		}
		if err := l.trace(ctx, input, r, run.EventFinalResponse, map[string]any{"contentLength": len(resp.Content)}); err != nil {
			return l.fail(ctx, input, r, err)
		}
		_ = l.emit(ctx, input, r, EventDone, map[string]any{
			"runId": r.RunID, "sessionId": r.SessionID, "status": r.Status, "result": r.Result,
			"usage": usage, "reliability": reliability, "modelMetrics": r.ModelMetrics,
		})

		return RunResult{
			Run:          *r,
			FinalMessage: finalMsg,
			Usage:        usage,
			Reliability:  reliability,
			ModelMetrics: r.ModelMetrics,
		}, nil
	}
}

func attachCurrentImages(history []corectx.Message, attachments []corectx.AttachmentInput) []corectx.Message {
	if len(attachments) == 0 {
		return history
	}
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == corectx.RoleUser {
			for _, att := range attachments {
				history[i].ImageParts = append(history[i].ImageParts, corectx.ImagePart{
					ID:       att.ID,
					MimeType: att.MimeType,
					Data:     att.Data,
				})
			}
			break
		}
	}
	return history
}

func (l *ConversationLoop) finishInterrupted(ctx context.Context, input ChatInput, r *run.Run, signal *InterruptSignal) (RunResult, error) {
	r.Status = run.StatusInterrupted
	r.Stage = run.StageInterrupted
	r.Result = run.Result{Kind: "interrupted", Message: "run interrupted by user"}
	r.EndedAt = l.now()
	l.update(r)
	if err := l.trace(ctx, input, r, run.EventRunInterrupted, map[string]any{"mode": signal.Mode()}); err != nil {
		return l.fail(ctx, input, r, err)
	}
	reason := "interrupted"
	if signal.Mode() == InterruptModeCancel {
		reason = "canceled"
		r.CancelledPermanent = true
		l.update(r)
	}
	_ = l.emit(ctx, input, r, EventError, map[string]any{
		"code": CodeInterrupted, "reason": reason, "runId": r.RunID,
	})
	return l.resultWithStats(r), nil
}

func (l *ConversationLoop) finishBudget(ctx context.Context, input ChatInput, r *run.Run, kind string) (RunResult, error) {
	r.Status = run.StatusBudgetExceeded
	r.Stage = run.StageBudgetExceeded
	r.Result = run.Result{Kind: "budget_exceeded", Message: "iteration budget exceeded: " + kind + " calls"}
	r.EndedAt = l.now()
	l.update(r)
	if err := l.trace(ctx, input, r, run.EventBudgetExceeded, map[string]any{"kind": kind}); err != nil {
		return l.fail(ctx, input, r, err)
	}
	_ = l.emit(ctx, input, r, EventError, map[string]any{
		"code": CodeBudgetExceeded, "reason": "budget_exceeded", "kind": kind,
	})
	return l.resultWithStats(r), nil
}

func (l *ConversationLoop) fail(ctx context.Context, input ChatInput, r *run.Run, err error) (RunResult, error) {
	log.Printf("run failed runId=%s sessionId=%s error=%s", r.RunID, r.SessionID, err)
	r.Status = run.StatusFailed
	r.Stage = run.StageFailed
	r.Result = run.Result{Kind: "failed", Message: err.Error()}
	r.EndedAt = l.now()
	l.update(r)
	_ = l.trace(ctx, input, r, run.EventRunFailed, map[string]any{"error": err.Error()})
	_ = l.emit(ctx, input, r, EventError, map[string]any{
		"code": CodeModelCallFailed, "reason": "failed", "message": err.Error(),
	})
	return l.resultWithStats(r), nil
}

func (l *ConversationLoop) resultWithStats(r *run.Run) RunResult {
	return RunResult{
		Run: *r,
		Usage: corectx.UsageInfo{
			InputTokens:  r.InputTokens,
			OutputTokens: r.OutputTokens,
		},
		Reliability: corectx.ReliabilitySignals{
			ModelCallCount:   r.ModelCallCount,
			ToolSuccessCount: r.ToolSuccessCount,
			ToolFailureCount: r.ToolFailureCount,
			ToolDeniedCount:  r.ToolDeniedCount,
			RunDuration:      corectx.Duration(l.runDuration(r)),
		},
		ModelMetrics: r.ModelMetrics,
	}
}

func (l *ConversationLoop) runDuration(r *run.Run) time.Duration {
	if r.StartedAt.IsZero() {
		return 0
	}
	return l.now().Sub(r.StartedAt)
}

func (l *ConversationLoop) recordUnfinishedExecutions(runID, sessionID, userID, roleID string, src entry.Source, calls []tool.Call) error {
	if l.Executions == nil {
		return nil
	}
	for _, c := range calls {
		if err := l.Executions.Record(tool.ToolExecutionRecord{
			RecordID:  "rec_" + run.NewTraceID(),
			RunID:     runID,
			SessionID: sessionID,
			UserID:    userID,
			RoleID:    roleID,
			Entry:     src,
			CallID:    c.CallID,
			ToolName:  c.ToolName,
			Status:    tool.ResultUnfinished,
			Arguments: c.Input,
			TraceID:   c.TraceID,
		}); err != nil {
			return err
		}
	}
	return nil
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

func (l *ConversationLoop) trace(ctx context.Context, input ChatInput, r *run.Run, eventType run.EventType, payload map[string]any) error {
	tr, err := l.recordTrace(r, eventType, payload)
	if err != nil {
		return err
	}
	_ = l.emit(ctx, input, r, EventTrace, traceToMap(tr))
	return nil
}

func (l *ConversationLoop) recordTrace(r *run.Run, eventType run.EventType, payload map[string]any) (run.Trace, error) {
	if l.Traces == nil {
		return run.Trace{}, nil
	}
	tr := run.Trace{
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
		Action:    traceAction(eventType),
		Detail:    payload,
		Timestamp: l.now(),
	}
	if err := l.Traces.Append(tr); err != nil {
		return run.Trace{}, err
	}
	return tr, nil
}

func (l *ConversationLoop) visibleTools(r *run.Run, input ChatInput) []corectx.ToolSpec {
	if l.Tools == nil {
		return nil
	}
	defs := l.Tools.VisibleDefinitions(
		string(r.UserID),
		string(r.SessionID),
		string(r.RunID),
		input.EnabledTools,
		l.Enablement,
	)
	out := make([]corectx.ToolSpec, 0, len(defs))
	for _, d := range defs {
		out = append(out, corectx.ToolSpec{
			Name:        d.Name,
			Description: d.Description,
			Parameters:  d.InputSchema,
		})
	}
	return out
}

func traceAction(eventType run.EventType) string {
	switch eventType {
	case run.EventRunStarted:
		return "run_started"
	case run.EventPromptBuilt:
		return "prompt_built"
	case run.EventModelRequested:
		return "model_requested"
	case run.EventModelResponded:
		return "model_responded"
	case run.EventModelFailed:
		return "model_failed"
	case run.EventToolCallParsed:
		return "tool_call_parsed"
	case run.EventToolCallReceived:
		return "tool_call_received"
	case run.EventToolExecutionStarted:
		return "tool_execution_started"
	case run.EventToolExecutionFinished:
		return "tool_execution_finished"
	case run.EventToolExecutionFailed:
		return "tool_execution_failed"
	case run.EventPermissionDenied:
		return "permission_denied"
	case run.EventContextCompressed:
		return "context_compressed"
	case run.EventSessionPersisted:
		return "session_persisted"
	case run.EventBackgroundReviewStarted:
		return "review_started"
	case run.EventBackgroundReviewFinished:
		return "review_finished"
	case run.EventFinalResponse:
		return "final_response"
	case run.EventRunFailed:
		return "run_failed"
	case run.EventRunInterrupted:
		return "run_interrupted"
	case run.EventBudgetExceeded:
		return "budget_exceeded"
	case run.EventStreamClientDisconnected:
		return "stream_client_disconnected"
	case run.EventPersonaChanged:
		return "persona_changed"
	case run.EventPersonaDenied:
		return "persona_denied"
	case run.EventPersonaResolved:
		return "persona_resolved"
	case run.EventIMConversationChanged:
		return "im_conversation_changed"
	default:
		return string(eventType)
	}
}

func traceToMap(tr run.Trace) map[string]any {
	b, _ := json.Marshal(tr)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	if out == nil {
		out = map[string]any{}
	}
	return out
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

func toolMessageCallID(c tool.Call) string {
	if c.ModelToolCallID != "" {
		return c.ModelToolCallID
	}
	return c.CallID
}

func validateToolCalls(calls []corectx.ToolCall) error {
	for _, c := range calls {
		if c.ID == "" {
			return fmt.Errorf("tool call missing id")
		}
		if c.Name == "" {
			return fmt.Errorf("tool call %q missing name", c.ID)
		}
	}
	return nil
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
