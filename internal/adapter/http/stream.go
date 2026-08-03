package httpapi

import (
	"encoding/json"
	"net/http"

	"numen/internal/adapter/sse"
	"numen/internal/core/agent"
)

func (s *Server) handleChatStream(w http.ResponseWriter, r *http.Request) {
	if s.App.Runtime == nil {
		writeError(w, http.StatusInternalServerError, "invalid", "NOT_CONFIGURED", "agent runtime not configured")
		return
	}
	var body chatRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "BAD_BODY", err.Error())
		return
	}
	if body.SessionID == "" || body.UserID == "" {
		writeError(w, http.StatusBadRequest, "invalid", "CONTEXT_REQUIRED", "sessionId and userId required")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	emitter := sse.New(w)
	_, err := s.App.Runtime.Chat(r.Context(), agent.ChatInput{
		SessionID:    body.SessionID,
		UserID:       body.UserID,
		Content:      body.Content,
		Instructions: body.Instructions,
		EnabledTools: body.EnableTools,
		Budget:       agent.IterationBudget{MaxModelCalls: body.MaxModelCalls, MaxToolCalls: body.MaxToolCalls},
		EventSink:    emitter,
	})
	if err != nil {
		_ = emitter.Emit(r.Context(), agent.StreamEvent{
			Type:    agent.EventError,
			Payload: map[string]any{"code": "CHAT_FAILED", "reason": "failed", "message": err.Error()},
		})
	}
}
