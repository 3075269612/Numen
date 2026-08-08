package cli

import (
	"context"
	"errors"

	"numen/internal/core/agent"
	corectx "numen/internal/core/context"
	"numen/internal/core/entry"
)

// Chat runs one plain-chat agent turn through the shared runtime.
func (a *App) Chat(ctx context.Context, session, user, message, instructions string, maxModelCalls, maxToolCalls int) {
	a.ChatWithRole(ctx, session, user, "default", message, instructions, nil, maxModelCalls, maxToolCalls)
}

// ChatWithRole runs one plain-chat agent turn with the full identity triple.
func (a *App) ChatWithRole(ctx context.Context, session, user, role, message, instructions string, attachments []corectx.AttachmentInput, maxModelCalls, maxToolCalls int) {
	if a.Runtime == nil {
		Failure("invalid", "NOT_CONFIGURED", "agent runtime not configured")
		return
	}
	res, err := a.Runtime.Chat(ctx, agent.ChatInput{
		SessionID:    session,
		UserID:       user,
		RoleID:       role,
		Entry:        entry.SourceCLI,
		Content:      message,
		Instructions: instructions,
		Attachments:  attachments,
		Budget:       agent.IterationBudget{MaxModelCalls: maxModelCalls, MaxToolCalls: maxToolCalls},
	})
	if err != nil {
		var ae *agent.Error
		if errors.As(err, &ae) {
			Failure("conflict", ae.Code, ae.Message)
			return
		}
		Failure("invalid", "CHAT_FAILED", err.Error())
		return
	}
	data := runView(res.Run, a.Mode)
	data["finalMessage"] = res.FinalMessage
	data["usage"] = res.Usage
	data["reliability"] = res.Reliability
	data["modelMetrics"] = res.ModelMetrics
	Success(data)
}
