package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"numen/internal/core/agent"
	corectx "numen/internal/core/context"
	"numen/internal/core/governance"
	"numen/internal/core/run"

	attachmentadapter "numen/internal/adapter/attachment"
)

type chatRequest struct {
	SessionID     string                    `json:"sessionId"`
	UserID        string                    `json:"userId"`
	RoleID        string                    `json:"roleId"`
	Content       string                    `json:"content"`
	Instructions  string                    `json:"instructions,omitempty"`
	EnableTools   []string                  `json:"enableTools,omitempty"`
	MaxModelCalls int                       `json:"maxModelCalls,omitempty"`
	MaxToolCalls  int                       `json:"maxToolCalls,omitempty"`
	Attachments   []corectx.AttachmentInput `json:"-"`
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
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
	})
	if err != nil {
		var ae *agent.Error
		if errors.As(err, &ae) {
			status := http.StatusBadRequest
			if ae.Code == agent.CodeRunActiveConflict || ae.Code == agent.CodeResumeInvalid {
				status = http.StatusConflict
			}
			if ae.Code == "SESSION_OWNERSHIP" {
				writeError(w, http.StatusForbidden, "denied", "IDENTITY_BOUNDARY", ae.Message, "", body.SessionID)
				return
			}
			writeError(w, status, "conflict", ae.Code, ae.Message, "", body.SessionID)
			return
		}
		writeError(w, http.StatusInternalServerError, "invalid", "CHAT_FAILED", err.Error(), "", body.SessionID)
		return
	}
	data := runView(res.Run, s.App.Mode)
	data["finalMessage"] = res.FinalMessage
	data["usage"] = res.Usage
	data["reliability"] = res.Reliability
	data["modelMetrics"] = res.ModelMetrics
	writeSuccess(w, http.StatusOK, data)
}

func (s *Server) decodeChatRequest(w http.ResponseWriter, r *http.Request) (chatRequest, error) {
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		return s.decodeMultipartChat(w, r)
	}
	var body chatRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return body, err
	}
	return body, nil
}

func (s *Server) decodeMultipartChat(w http.ResponseWriter, r *http.Request) (chatRequest, error) {
	var body chatRequest
	limit := s.App.Policy.MaxAttachmentBytes
	if limit <= 0 {
		limit = 10 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit+(1<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		return body, err
	}
	for {
		part, perr := mr.NextPart()
		if perr == io.EOF {
			break
		}
		if perr != nil {
			return body, perr
		}
		if part.FileName() != "" {
			att, aerr := attachmentadapter.FromMultipart(part, s.App.Policy, len(body.Attachments))
			if aerr != nil {
				s.traceAttachmentReject(part.FormName(), aerr, body.SessionID, body.UserID)
				return body, aerr
			}
			body.Attachments = append(body.Attachments, att)
			continue
		}
		data, rerr := io.ReadAll(io.LimitReader(part, 1<<20))
		if rerr != nil {
			return body, rerr
		}
		value := string(data)
		switch part.FormName() {
		case "sessionId":
			body.SessionID = value
		case "userId":
			body.UserID = value
		case "roleId":
			body.RoleID = value
		case "content":
			body.Content = value
		case "instructions":
			body.Instructions = value
		case "enableTools":
			_ = json.Unmarshal(data, &body.EnableTools)
		case "maxModelCalls":
			body.MaxModelCalls, _ = strconv.Atoi(value)
		case "maxToolCalls":
			body.MaxToolCalls, _ = strconv.Atoi(value)
		}
	}
	return body, nil
}

func (s *Server) writeChatDecodeError(w http.ResponseWriter, err error, sessionID string) {
	var ae *attachmentadapter.Error
	if errors.As(err, &ae) {
		writeError(w, http.StatusBadRequest, "invalid", ae.Code, ae.Message, "", sessionID)
		return
	}
	writeError(w, http.StatusBadRequest, "invalid", "BAD_BODY", err.Error(), "", sessionID)
}

func (s *Server) traceAttachmentReject(ref string, err error, sessionID, userID string) {
	if s.App.Traces == nil {
		return
	}
	code, message := "INVALID_ATTACHMENT", err.Error()
	if ae, ok := err.(*attachmentadapter.Error); ok {
		code, message = ae.Code, ae.Message
	}
	_ = s.App.Traces.Append(run.Trace{
		TraceID:   run.NewTraceID(),
		SessionID: sessionID,
		UserID:    userID,
		EventType: run.EventAttachmentRejected,
		Kind:      "attachment",
		Action:    "attachment_rejected",
		Detail:    map[string]any{"code": code, "message": message, "ref": ref},
		Timestamp: time.Now(),
	})
}
