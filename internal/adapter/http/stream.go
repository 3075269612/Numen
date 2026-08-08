package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"numen/internal/adapter/sse"
	"numen/internal/core/agent"
	"numen/internal/core/entry"
	"numen/internal/core/governance"
	"numen/internal/core/run"
)

func (s *Server) handleChatStream(w http.ResponseWriter, r *http.Request) {
	if s.App.Runtime == nil {
		writeError(w, http.StatusInternalServerError, "invalid", "NOT_CONFIGURED", "agent runtime not configured")
		return
	}
	body, err := s.decodeChatRequest(w, r)
	if err != nil {
		s.writeChatDecodeError(w, err, "")
		return
	}
	if body.SessionID == "" || body.UserID == "" {
		writeError(w, http.StatusBadRequest, "invalid", "CONTEXT_REQUIRED", "sessionId and userId required", "", body.SessionID)
		return
	}
	if body.RoleID == "" {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", "roleId required", "", body.SessionID)
		return
	}
	id := governance.Identity{UserID: body.UserID, SessionID: body.SessionID, RoleID: body.RoleID}
	if err := id.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", err.Error(), "", body.SessionID)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	emitter := sse.New(w)
	var targetMu sync.Mutex
	var targetRunID string
	var pendingReviewTraces []run.Trace
	removeSink := func() {}
	if s.App.ReviewScheduler != nil && s.App.ReviewScheduler.Enabled {
		removeSink = s.addTraceSink(func(tr run.Trace) {
			targetMu.Lock()
			defer targetMu.Unlock()
			if targetRunID == "" {
				pendingReviewTraces = append(pendingReviewTraces, tr)
				return
			}
			if tr.RunID == targetRunID {
				_ = emitter.Emit(context.Background(), agent.StreamEvent{
					Type:      agent.EventTrace,
					RunID:     tr.RunID,
					SessionID: tr.SessionID,
					Payload:   traceToMap(tr),
				})
			}
		})
		defer removeSink()
	}
	res, err := s.App.Runtime.Chat(r.Context(), agent.ChatInput{
		SessionID:    body.SessionID,
		UserID:       body.UserID,
		RoleID:       body.RoleID,
		Entry:        requestEntry(r),
		Content:      body.Content,
		Instructions: body.Instructions,
		EnabledTools: body.EnableTools,
		Attachments:  body.Attachments,
		Budget:       agent.IterationBudget{MaxModelCalls: body.MaxModelCalls, MaxToolCalls: body.MaxToolCalls},
		EventSink:    emitter,
	})
	if err == nil {
		targetMu.Lock()
		targetRunID = string(res.Run.RunID)
		pending := pendingReviewTraces
		pendingReviewTraces = nil
		targetMu.Unlock()
		for _, tr := range pending {
			if tr.RunID == targetRunID {
				_ = emitter.Emit(context.Background(), agent.StreamEvent{
					Type:      agent.EventTrace,
					RunID:     tr.RunID,
					SessionID: tr.SessionID,
					Payload:   traceToMap(tr),
				})
			}
		}
	}
	if err != nil {
		_ = emitter.Emit(r.Context(), agent.StreamEvent{
			Type:    agent.EventError,
			Payload: map[string]any{"code": "CHAT_FAILED", "reason": "failed", "message": err.Error()},
		})
	}
	if err == nil && s.App.ReviewScheduler != nil && s.App.ReviewScheduler.Enabled {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			reviews, _ := s.App.Reviews.ListByRun(string(res.Run.RunID))
			done := len(reviews) > 0
			for _, rv := range reviews {
				if rv.Status != "succeeded" && rv.Status != "failed" {
					done = false
					break
				}
			}
			if done {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func requestEntry(r *http.Request) entry.Source {
	if raw := r.Header.Get("X-Numen-Entry"); raw != "" {
		return entry.NormalizeSource(raw)
	}
	return entry.SourceREST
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
