package dispatcher

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"numen/internal/core/approval"
	"numen/internal/core/artifact"
	"numen/internal/core/permission"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

// Dispatcher runs each tool call as an independent failable unit through
// the unified registry, permission, validation, and recording pipeline.
type Dispatcher struct {
	Registry      *tool.Registry
	Approvals     approval.Store
	Traces        run.TraceStore
	Executions    tool.ToolExecutionStore
	Artifacts     artifact.Store
	Permissions   permission.Policy
	Enablement    *tool.Enablement
	ContentBudget int
	PollInterval  time.Duration
	Now           func() time.Time
}

func New(reg *tool.Registry, approvals approval.Store, traces run.TraceStore) *Dispatcher {
	return &Dispatcher{
		Registry:      reg,
		Approvals:     approvals,
		Traces:        traces,
		Permissions:   permission.NewDefault(),
		ContentBudget: tool.DefaultContentBudget,
		PollInterval:  25 * time.Millisecond,
		Now:           time.Now,
	}
}

func (d *Dispatcher) Dispatch(ctx context.Context, req tool.Request) tool.Response {
	resp := tool.Response{Calls: make([]tool.Call, 0, len(req.Calls))}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var errMu sync.Mutex
	var errs []error
	for _, call := range req.Calls {
		call := call
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := d.dispatchOne(ctx, req, &call); err != nil {
				errMu.Lock()
				errs = append(errs, err)
				errMu.Unlock()
			}
			mu.Lock()
			resp.Calls = append(resp.Calls, call)
			mu.Unlock()
		}()
	}
	wg.Wait()
	resp.Err = errors.Join(errs...)
	return resp
}

func (d *Dispatcher) dispatchOne(ctx context.Context, req tool.Request, call *tool.Call) error {
	call.RunID = req.RunID
	call.Status = tool.CallRunning
	call.StartedAt = d.now()
	call.TraceID = run.NewTraceID()
	if err := d.traceToolEvent(req, call, run.EventToolExecutionStarted, "tool_execution_started", map[string]any{
		"tool": call.ToolName, "callId": call.CallID,
	}); err != nil {
		return err
	}

	toolCtx := run.WithRunContext(ctx, run.RunContext{
		RunID:     req.RunID,
		SessionID: req.SessionID,
		UserID:    req.UserID,
	})
	if req.ToolTimeout > 0 {
		var cancel context.CancelFunc
		toolCtx, cancel = context.WithTimeout(toolCtx, req.ToolTimeout)
		defer cancel()
	}

	handler, ok := d.Registry.Get(call.ToolName)
	def, hasDef := d.Registry.Definition(call.ToolName)
	if !ok || !hasDef {
		result := tool.Error(tool.KindInvalid, tool.CodeUnknownTool, "unknown tool "+call.ToolName)
		return d.finish(req, call, result)
	}
	if call.RiskLevel == "" {
		call.RiskLevel = def.RiskLevel
	}

	enablement := d.Enablement
	if enablement == nil {
		enablement = &tool.Enablement{}
	}
	if !enablement.IsEnabled(call.ToolName, req.UserID, req.SessionID, req.RunID, req.EnabledTools) {
		if err := d.tracePermission(req, call, "tool_disabled", "disabled by enablement policy"); err != nil {
			return err
		}
		result := tool.Error(tool.KindInvalid, tool.CodeToolDisabled, "tool "+call.ToolName+" is disabled for this context")
		return d.finish(req, call, result)
	}

	if d.Permissions != nil {
		dec := d.Permissions.Allowed(def)
		if !dec.Allowed && !dec.RequiresApproval {
			if err := d.tracePermission(req, call, "permission_denied", dec.Reason); err != nil {
				return err
			}
			result := tool.Denied(tool.CodePermissionDenied, "tool "+call.ToolName+" denied by permission policy: "+dec.Reason)
			return d.finish(req, call, result)
		}
		if err := d.tracePermission(req, call, "permission_allowed", dec.PolicyName); err != nil {
			return err
		}
	}

	if tool.RequiresApproval(call.RiskLevel) {
		if blocked := d.approvalGate(toolCtx, req, call); blocked != nil {
			return d.finish(req, call, *blocked)
		}
	}

	if call.Input == nil {
		call.Input = map[string]any{}
	}
	if err := tool.ValidateInput(def.InputSchema, call.Input); err != nil {
		result := tool.Error(tool.KindInvalid, tool.CodeSchemaViolation, "input does not match schema: "+err.Error())
		return d.finish(req, call, result)
	}

	result := safeRun(toolCtx, handler, call.Input)
	return d.finish(req, call, result)
}

func (d *Dispatcher) finish(req tool.Request, call *tool.Call, result tool.Result) error {
	result.StartedAt = call.StartedAt
	result.FinishedAt = d.now()
	raw := tool.NormalizeResultContent(result)
	preview, external := tool.PreviewContent(raw, d.ContentBudget)
	result.Content = preview
	if external && d.Artifacts != nil {
		id := fmt.Sprintf("art_%s", call.TraceID)
		if err := d.Artifacts.Create(artifact.ToolArtifact{
			ArtifactID:  id,
			CallID:      call.CallID,
			ToolName:    call.ToolName,
			ContentType: "text/plain",
			SizeBytes:   int64(len(raw)),
			Content:     raw,
			CreatedAt:   d.now(),
		}); err != nil {
			result = tool.Error(tool.KindToolError, "ARTIFACT_WRITE_FAILED", err.Error())
			result.Content = "Tool execution failed: artifact write failed"
			result.ArtifactRef = ""
		} else {
			result.Content = preview + "\nartifactRef: artifact:" + id
			result.ArtifactRef = "artifact:" + id
		}
	}
	call.Result = result
	call.Status = statusFor(result)
	call.EndedAt = d.now()
	var errs []error
	if err := d.record(req, call); err != nil {
		errs = append(errs, err)
	}
	if err := d.traceTool(req, call); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (d *Dispatcher) approvalGate(ctx context.Context, req tool.Request, call *tool.Call) *tool.Result {
	if a, err := d.Approvals.GetByCallID(call.CallID); err == nil {
		switch a.Status {
		case approval.StatusApproved:
			return nil
		case approval.StatusRejected:
			r := tool.Denied("APPROVAL_REJECTED", "high-risk call rejected by approver")
			r.TraceID = a.TraceID
			return &r
		}
	}
	a := approval.Request{
		ApprovalID: approval.NewID(),
		RunID:      req.RunID,
		CallID:     call.CallID,
		UserID:     req.UserID,
		RiskLevel:  string(call.RiskLevel),
		Status:     approval.StatusPending,
		TraceID:    call.TraceID,
	}
	_ = d.Approvals.Create(a)
	d.traceApproval(req, call, "approval_pending", a.ApprovalID)

	ticker := time.NewTicker(d.PollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			r := tool.Error(tool.KindTimeout, "APPROVAL_TIMEOUT", "approval not decided before timeout")
			return &r
		case <-ticker.C:
			cur, err := d.Approvals.Get(a.ApprovalID)
			if err != nil {
				continue
			}
			switch cur.Status {
			case approval.StatusApproved:
				return nil
			case approval.StatusRejected:
				r := tool.Denied("APPROVAL_REJECTED", "high-risk call rejected by approver")
				r.TraceID = cur.TraceID
				return &r
			}
		}
	}
}

func (d *Dispatcher) record(req tool.Request, call *tool.Call) error {
	if d.Executions == nil {
		return nil
	}
	summary := call.Result.Content
	if len(summary) > 500 {
		summary = summary[:500]
	}
	errorMessage := ""
	if call.Result.Message != "" {
		errorMessage = call.Result.Message
	} else if call.Result.ErrorKind != "" {
		errorMessage = string(call.Result.ErrorKind) + ": " + call.Result.Code
	}
	return d.Executions.Record(tool.ToolExecutionRecord{
		RecordID:            "rec_" + call.TraceID,
		RunID:               req.RunID,
		SessionID:           req.SessionID,
		UserID:              req.UserID,
		CallID:              call.CallID,
		ToolName:            call.ToolName,
		Status:              recordStatus(call),
		Code:                call.Result.Code,
		Arguments:           call.Input,
		ModelVisibleContent: call.Result.Content,
		ErrorMessage:        errorMessage,
		ResultSummary:       summary,
		ArtifactRef:         call.Result.ArtifactRef,
		TraceID:             call.TraceID,
		StartedAt:           call.StartedAt,
		FinishedAt:          call.EndedAt,
	})
}

func (d *Dispatcher) traceTool(req tool.Request, call *tool.Call) error {
	if d.Traces == nil {
		return nil
	}
	eventType := run.EventToolExecutionFinished
	action := "tool_execution_finished"
	if call.Status == tool.CallFailed || call.Status == tool.CallTimedOut {
		eventType = run.EventToolExecutionFailed
		action = "tool_execution_failed"
	}
	detail := map[string]any{"tool": call.ToolName, "status": string(call.Status), "resultStatus": string(call.Result.Status)}
	if call.Result.Code != "" {
		detail["code"] = call.Result.Code
	}
	if call.Result.ArtifactRef != "" {
		detail["artifactRef"] = call.Result.ArtifactRef
	}
	if call.Result.Status == tool.ResultDenied {
		eventType = run.EventPermissionDenied
		action = "permission_denied"
	}
	return d.Traces.Append(run.Trace{
		TraceID:   call.TraceID,
		RunID:     req.RunID,
		SessionID: req.SessionID,
		UserID:    req.UserID,
		Step:      -1,
		EventType: eventType,
		Payload:   detail,
		Kind:      "tool",
		Action:    action,
		Detail:    detail,
		Timestamp: d.now(),
	})
}

func (d *Dispatcher) traceToolEvent(req tool.Request, call *tool.Call, eventType run.EventType, action string, detail map[string]any) error {
	if d.Traces == nil {
		return nil
	}
	return d.Traces.Append(run.Trace{
		TraceID:   run.NewTraceID(),
		RunID:     req.RunID,
		SessionID: req.SessionID,
		UserID:    req.UserID,
		Step:      -1,
		EventType: eventType,
		Payload:   detail,
		Kind:      "tool",
		Action:    action,
		Detail:    detail,
		Timestamp: d.now(),
	})
}

func (d *Dispatcher) tracePermission(req tool.Request, call *tool.Call, action, reason string) error {
	if d.Traces == nil {
		return nil
	}
	eventType := run.EventPermissionDenied
	if action == "permission_allowed" {
		eventType = ""
	}
	return d.Traces.Append(run.Trace{
		TraceID:   run.NewTraceID(),
		RunID:     req.RunID,
		SessionID: req.SessionID,
		UserID:    req.UserID,
		Step:      -1,
		EventType: eventType,
		Payload:   map[string]any{"tool": call.ToolName, "callId": call.CallID, "reason": reason},
		Kind:      "permission",
		Action:    action,
		Detail:    map[string]any{"tool": call.ToolName, "callId": call.CallID, "reason": reason},
		Timestamp: d.now(),
	})
}

func (d *Dispatcher) traceApproval(req tool.Request, call *tool.Call, action, approvalID string) {
	if d.Traces == nil {
		return
	}
	_ = d.Traces.Append(run.Trace{
		TraceID:   run.NewTraceID(),
		RunID:     req.RunID,
		SessionID: req.SessionID,
		UserID:    req.UserID,
		Kind:      "approval",
		Action:    action,
		Detail:    map[string]any{"approvalId": approvalID, "callId": call.CallID},
		Timestamp: d.now(),
	})
}

func (d *Dispatcher) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func safeRun(ctx context.Context, t tool.Tool, input map[string]any) (res tool.Result) {
	defer func() {
		if r := recover(); r != nil {
			res = tool.Error(tool.KindCrash, tool.CodeToolCrash, fmt.Sprintf("tool panicked: %v", r))
		}
	}()
	res = t.Run(ctx, input)
	switch ctx.Err() {
	case context.DeadlineExceeded:
		res = tool.Error(tool.KindTimeout, tool.CodeToolTimeout, "tool exceeded timeout")
	case context.Canceled:
		res = tool.Error(tool.KindTimeout, "TOOL_CANCELLED", "tool call cancelled")
	}
	return res
}

func statusFor(r tool.Result) tool.Status {
	switch r.Status {
	case tool.ResultSuccess:
		return tool.CallSucceeded
	case tool.ResultDenied:
		return tool.CallFailed
	}
	switch r.ErrorKind {
	case tool.KindTimeout:
		return tool.CallTimedOut
	default:
		return tool.CallFailed
	}
}

func recordStatus(call *tool.Call) tool.ResultStatus {
	if call.Result.Status == tool.ResultDenied {
		return tool.ResultDenied
	}
	switch call.Status {
	case tool.CallSucceeded:
		return tool.ResultSuccess
	case tool.CallTimedOut:
		return tool.ResultTimedOut
	case tool.CallCancelled:
		return tool.ResultCancelled
	case tool.CallUnfinished:
		return tool.ResultUnfinished
	default:
		return tool.ResultError
	}
}
