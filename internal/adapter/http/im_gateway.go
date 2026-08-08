package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"numen/internal/adapter/im/local"
	"numen/internal/adapter/sse"
	"numen/internal/core/agent"
	coreim "numen/internal/core/im"
	"numen/internal/core/run"
)

func (s *Server) imGateway() *local.Gateway {
	return &local.Gateway{
		Bindings: s.App.IMBindings,
		Messages: s.App.IMMessages,
		Now:      s.Now,
	}
}

func (s *Server) handleIMBindStart(w http.ResponseWriter, r *http.Request) {
	if s.App.IMBindings == nil || s.App.IMMessages == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "IM_UNAVAILABLE", "im gateway not configured")
		return
	}
	userID, ok := s.authenticatedWebUser(w, r)
	if !ok {
		return
	}
	var body struct {
		AccountID string `json:"accountId"`
		UserID    string `json:"userId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "BAD_BODY", err.Error())
		return
	}
	body.UserID = userID
	b, err := s.imGateway().StartBinding(body.AccountID, body.UserID)
	if err != nil {
		code := "BINDING_FAILED"
		if errors.Is(err, local.ErrAlreadyBound) {
			code = "BINDING_CONFLICT"
		}
		writeError(w, http.StatusConflict, "conflict", code, err.Error())
		return
	}
	s.trace("im", "im_binding_started", map[string]any{"accountId": b.AccountID, "code": b.Code})
	writeSuccess(w, http.StatusOK, map[string]any{
		"accountId": b.AccountID,
		"code":      b.Code,
		"payload":   string(coreim.NewQRCodePayload(b.Code)),
		"expiresAt": b.ExpiresAt,
	})
}

func (s *Server) handleIMBindConfirm(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AccountID string `json:"accountId"`
		Code      string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "BAD_BODY", err.Error())
		return
	}
	b, err := s.imGateway().ConfirmBinding(body.AccountID, body.Code)
	if err != nil {
		code := "BINDING_CONFIRM_FAILED"
		switch {
		case errors.Is(err, local.ErrBindingExpired):
			code = "BINDING_EXPIRED"
		case errors.Is(err, local.ErrBindingConflict):
			code = "BINDING_CONFLICT"
		case errors.Is(err, local.ErrAlreadyBound):
			code = "ACCOUNT_ALREADY_BOUND"
		}
		writeError(w, http.StatusConflict, "conflict", code, err.Error())
		return
	}
	s.trace("im", "im_binding_confirmed", map[string]any{"accountId": b.AccountID, "userId": b.UserID})
	writeSuccess(w, http.StatusOK, map[string]any{
		"accountId": b.AccountID,
		"userId":    b.UserID,
		"bound":     b.Active,
	})
}

func (s *Server) handleIMBindingStatus(w http.ResponseWriter, r *http.Request) {
	if s.App.IMBindings == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "IM_UNAVAILABLE", "im gateway not configured")
		return
	}
	accountID := r.URL.Query().Get("accountId")
	if accountID == "" {
		writeError(w, http.StatusBadRequest, "invalid", "ACCOUNT_REQUIRED", "accountId required")
		return
	}
	b, err := s.App.IMBindings.GetByAccount(accountID)
	if err != nil || !b.Active {
		writeSuccess(w, http.StatusOK, map[string]any{"accountId": accountID, "bound": false})
		return
	}
	writeSuccess(w, http.StatusOK, map[string]any{
		"accountId": b.AccountID,
		"userId":    b.UserID,
		"bound":     b.Active,
		"sessionId": b.CurrentSessionID,
		"roleId":    b.CurrentRoleID,
	})
}

func (s *Server) handleIMSend(w http.ResponseWriter, r *http.Request) {
	if s.App.Runtime == nil || s.App.IMBindings == nil || s.App.IMMessages == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "IM_UNAVAILABLE", "im gateway or runtime not configured")
		return
	}
	var body struct {
		AccountID string `json:"accountId"`
		Content   string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "BAD_BODY", err.Error())
		return
	}
	b, err := s.App.IMBindings.GetByAccount(body.AccountID)
	if err != nil || !b.Active {
		if s.App.IMMessages != nil {
			_, _ = s.imGateway().AppendOutbound(body.AccountID, "请先扫码绑定身份后再发送消息。", "", "", "", "")
		}
		writeError(w, http.StatusForbidden, "denied", "IM_NOT_BOUND", "im account is not bound")
		return
	}
	sessionID, roleID := bindingSession(b)
	if strings.HasPrefix(body.Content, "/session ") || strings.HasPrefix(body.Content, "/role ") {
		updated, merr := applyIMCommand(b, body.Content)
		if merr != nil {
			writeError(w, http.StatusBadRequest, "invalid", "IM_COMMAND_INVALID", merr.Error())
			return
		}
		_ = s.App.IMBindings.Update(updated)
		sessionID, roleID = bindingSession(updated)
		if s.App.Traces != nil {
			_ = s.App.Traces.Append(run.Trace{
				TraceID:   run.NewTraceID(),
				SessionID: sessionID,
				UserID:    updated.UserID,
				RoleID:    roleID,
				Entry:     "im",
				EventType: run.EventIMConversationChanged,
				Kind:      "im",
				Action:    "im_conversation_changed",
				Detail: map[string]any{
					"accountId": updated.AccountID,
					"sessionId": sessionID,
					"roleId":    roleID,
				},
				Timestamp: time.Now(),
			})
		}
		writeSuccess(w, http.StatusOK, map[string]any{"sessionId": sessionID, "roleId": roleID})
		return
	}
	inbound, err := s.imGateway().AppendInbound(body.AccountID, body.Content, sessionID, roleID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "tool_error", "IM_MESSAGE_FAILED", err.Error())
		return
	}
	go s.runIMChat(r, body.AccountID, b, sessionID, roleID, body.Content, inbound.MessageID)
	writeSuccess(w, http.StatusAccepted, map[string]any{"messageId": inbound.MessageID, "status": "queued"})
}

func (s *Server) runIMChat(r *http.Request, accountID string, b coreim.Binding, sessionID, roleID, content, inboundID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	type chatOutcome struct {
		res agent.RunResult
		err error
	}
	outCh := make(chan chatOutcome, 1)
	go func() {
		res, err := s.App.Runtime.Chat(ctx, agent.ChatInput{
			SessionID: sessionID,
			UserID:    b.UserID,
			RoleID:    roleID,
			Entry:     "im",
			Content:   content,
			Budget:    agent.IterationBudget{MaxModelCalls: 30, MaxToolCalls: 100},
		})
		outCh <- chatOutcome{res: res, err: err}
	}()
	hinted := map[string]bool{}
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case out := <-outCh:
			if out.err != nil {
				_, _ = s.imGateway().AppendOutbound(accountID, "Agent 处理失败: "+out.err.Error(), sessionID, roleID, "", "")
				return
			}
			_, _ = s.imGateway().AppendOutbound(accountID, out.res.FinalMessage.Content, sessionID, roleID, string(out.res.Run.RunID), "")
			return
		case <-ctx.Done():
			_, _ = s.imGateway().AppendOutbound(accountID, "Agent 处理超时", sessionID, roleID, "", "")
			return
		case <-ticker.C:
			pending, _ := s.App.Approvals.List("pending")
			for _, a := range pending {
				if a.UserID == b.UserID && a.SessionID == sessionID && !hinted[a.ApprovalID] {
					hinted[a.ApprovalID] = true
					_, _ = s.imGateway().AppendOutbound(accountID,
						"高风险操作已进入审批: "+a.ApprovalID,
						sessionID, roleID, a.RunID, a.ApprovalID)
				}
			}
		}
	}
}

func (s *Server) handleIMMessages(w http.ResponseWriter, r *http.Request) {
	accountID := r.URL.Query().Get("accountId")
	if accountID == "" {
		writeError(w, http.StatusBadRequest, "invalid", "ACCOUNT_REQUIRED", "accountId required")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	messages, err := s.App.IMMessages.ListByAccount(accountID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "tool_error", "IM_MESSAGES_FAILED", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, map[string]any{"messages": messages})
}

func (s *Server) handleIMStream(w http.ResponseWriter, r *http.Request) {
	accountID := r.URL.Query().Get("accountId")
	if accountID == "" {
		writeError(w, http.StatusBadRequest, "invalid", "ACCOUNT_REQUIRED", "accountId required")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	emitter := sse.New(w)
	last := 0
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			msgs, _ := s.App.IMMessages.ListByAccount(accountID, 0)
			if len(msgs) > last {
				for _, m := range msgs[last:] {
					_ = emitter.Emit(r.Context(), agent.StreamEvent{
						Type: agent.EventType(m.Direction),
						Payload: map[string]any{
							"messageId": m.MessageID,
							"content":   m.Content,
							"status":    m.Status,
						},
					})
				}
				last = len(msgs)
			}
		}
	}
}

func bindingSession(b coreim.Binding) (string, string) {
	sessionID := b.CurrentSessionID
	if sessionID == "" {
		sessionID = b.DefaultSessionID
	}
	if sessionID == "" {
		sessionID = "s-" + b.UserID
	}
	roleID := b.CurrentRoleID
	if roleID == "" {
		roleID = b.DefaultRoleID
	}
	if roleID == "" {
		roleID = "default"
	}
	return sessionID, roleID
}

func applyIMCommand(b coreim.Binding, content string) (coreim.Binding, error) {
	parts := strings.Fields(content)
	if len(parts) != 2 {
		return b, errors.New("usage: /session <sessionId> or /role <roleId>")
	}
	switch parts[0] {
	case "/session":
		b.CurrentSessionID = parts[1]
	case "/role":
		b.CurrentRoleID = parts[1]
	default:
		return b, errors.New("unknown command")
	}
	return b, nil
}
