package httpapi

import (
	"encoding/json"
	"net/http"
)

type ErrorBody struct {
	Kind      string `json:"kind"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	TraceID   string `json:"traceId,omitempty"`
	RunID     string `json:"runId,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
}

type envelope struct {
	OK    bool       `json:"ok"`
	Data  any        `json:"data,omitempty"`
	Error *ErrorBody `json:"error,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeSuccess(w http.ResponseWriter, status int, data any) {
	writeJSON(w, status, envelope{OK: true, Data: data})
}

func writeError(w http.ResponseWriter, status int, kind, code, message string, ids ...string) {
	body := &ErrorBody{Kind: kind, Code: code, Message: message}
	if len(ids) > 0 {
		body.RunID = ids[0]
	}
	if len(ids) > 1 {
		body.SessionID = ids[1]
	}
	writeJSON(w, status, envelope{OK: false, Error: body})
}
