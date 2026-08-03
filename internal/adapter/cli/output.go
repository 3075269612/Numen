package cli

import (
	"encoding/json"
	"fmt"
)

type ErrorBody struct {
	Kind    string `json:"kind"`
	Code    string `json:"code"`
	Message string `json:"message"`
	TraceID string `json:"traceId,omitempty"`
}

type Envelope struct {
	OK    bool       `json:"ok"`
	Data  any        `json:"data,omitempty"`
	Error *ErrorBody `json:"error,omitempty"`
}

func Print(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

func Success(data any) {
	Print(Envelope{OK: true, Data: data})
}

func Failure(kind, code, message string) {
	Print(Envelope{OK: false, Error: &ErrorBody{Kind: kind, Code: code, Message: message}})
}
