package dispatcher

import (
	"context"
	"fmt"
	"sync"
	"time"

	"numen/internal/core/approval"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

// Dispatcher runs each tool call as an independent failable unit.
type Dispatcher struct {
	Registry     *tool.Registry
	Approvals    approval.Store
	Traces       run.TraceStore
	PollInterval time.Duration
	Now          func() time.Time
}

func New(reg *tool.Registry, approvals approval.Store, traces run.TraceStore) *Dispatcher {
	return &Dispatcher{
		Registry:     reg,
		Approvals:    approvals,
		Traces:       traces,
		PollInterval: 25 * time.Millisecond,
		Now:          time.Now,
	}
}

func (d *Dispatcher) Dispatch(ctx context.Context, req tool.Request) tool.Response {
	resp := tool.Response{Calls: make([]tool.Call, 0, len(req.Calls))}
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, call := range req.Calls {
		call := call
		wg.Add(1)
		go func() {
			defer wg.Done()
			d.dispatchOne(ctx, req, &call)
			mu.Lock()
			resp.Calls = append(resp.Calls, call)
			mu.Unlock()
		}()
	}
	wg.Wait()
	return resp
}

func (d *Dispatcher) dispatchOne(ctx context.Context, req tool.Request, call *tool.Call) {
	call.RunID = req.RunID
	call.Status = tool.CallRunning
	call.StartedAt = d.now()
	call.TraceID = run.NewTraceID()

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

	var result tool.Result
	t, ok := d.Registry.Get(call.ToolName)
	if !ok {
		result = tool.Error(tool.KindInvalid, "UNKNOWN_TOOL", "unknown tool "+call.ToolName)
	} else {
		if call.RiskLevel == "" {
			call.RiskLevel = t.Risk()
		}
		if tool.RequiresApproval(call.RiskLevel) {
			if blocked := d.approvalGate(toolCtx, req, call); blocked != nil {
				result = *blocked
				call.Result = result
				call.Status = statusFor(result)
				call.EndedAt = d.now()
				d.traceTool(req, call)
				return
			}
		}
		result = safeRun(toolCtx, t, call.Input)
	}
	call.Result = result
	call.Status = statusFor(result)
	call.EndedAt = d.now()
	d.traceTool(req, call)
}

func (d *Dispatcher) approvalGate(ctx context.Context, req tool.Request, call *tool.Call) *tool.Result {
	if a, err := d.Approvals.GetByCallID(call.CallID); err == nil {
		switch a.Status {
		case approval.StatusApproved:
			return nil
		case approval.StatusRejected:
			r := tool.Error(tool.KindDenied, "APPROVAL_REJECTED", "high-risk call rejected by approver")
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
				r := tool.Error(tool.KindDenied, "APPROVAL_REJECTED", "high-risk call rejected by approver")
				r.TraceID = cur.TraceID
				return &r
			}
		}
	}
}

func (d *Dispatcher) traceTool(req tool.Request, call *tool.Call) {
	if d.Traces == nil {
		return
	}
	detail := map[string]any{"tool": call.ToolName, "status": string(call.Status)}
	if call.Result.Code != "" {
		detail["code"] = call.Result.Code
	}
	_ = d.Traces.Append(run.Trace{
		TraceID:   call.TraceID,
		RunID:     req.RunID,
		SessionID: req.SessionID,
		UserID:    req.UserID,
		Kind:      "tool",
		Action:    call.ToolName,
		Detail:    detail,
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
			res = tool.Error(tool.KindCrash, "TOOL_CRASH", fmt.Sprintf("tool panicked: %v", r))
		}
	}()
	res = t.Run(ctx, input)
	switch ctx.Err() {
	case context.DeadlineExceeded:
		res = tool.Error(tool.KindTimeout, "TOOL_TIMEOUT", "tool exceeded timeout")
	case context.Canceled:
		res = tool.Error(tool.KindTimeout, "TOOL_CANCELLED", "tool call cancelled")
	}
	return res
}

func statusFor(r tool.Result) tool.Status {
	switch r.ErrorKind {
	case tool.KindTimeout:
		return tool.CallTimedOut
	case tool.KindDenied, tool.KindCrash, tool.KindInvalid, tool.KindToolError, tool.KindNotFound, tool.KindConflict:
		return tool.CallFailed
	default:
		if r.Kind == "success" {
			return tool.CallSucceeded
		}
		return tool.CallFailed
	}
}
