package openai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	corectx "numen/internal/core/context"
)

func TestChatNonStreamResponse(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		var body openAIRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Stream || body.Model != "m" || len(body.Tools) != 1 {
			t.Fatalf("unexpected request: %+v", body)
		}
		writeJSON(t, w, openAIResponse{
			Choices: []openAIChoice{{
				Message: openAIMessage{
					Content: "hello",
					ToolCalls: []openAIToolCall{{
						ID:   "call_1",
						Type: "function",
						Function: openAIFunction{
							Name:      "calculator",
							Arguments: `{"expression":"1+2"}`,
						},
					}},
				},
				FinishReason: "tool_calls",
			}},
			Usage: &openAIUsage{PromptTokens: 10, CompletionTokens: 5},
		})
	}))
	defer ts.Close()
	c, err := NewClient(Config{BaseURL: ts.URL + "/v1", Model: "m", Timeout: "2s"})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Chat(context.Background(), corectx.ChatRequest{
		Messages: []corectx.Message{{ID: "u1", Role: corectx.RoleUser, Content: "calc"}},
		Tools:    []corectx.ToolSpec{{Name: "calculator", Parameters: map[string]any{"type": "object"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "hello" || resp.FinishReason != "tool_calls" || len(resp.ToolCalls) != 1 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.ToolCalls[0].Name != "calculator" || resp.ToolCalls[0].Arguments["expression"] != "1+2" {
		t.Fatalf("unexpected tool call: %+v", resp.ToolCalls[0])
	}
	if resp.Usage.InputTokens != 10 || resp.Usage.OutputTokens != 5 {
		t.Fatalf("unexpected usage: %+v", resp.Usage)
	}
}

func TestChatSendsImageContentPart(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body openAIRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Messages) != 1 {
			t.Fatalf("expected one message, got %d", len(body.Messages))
		}
		parts, ok := body.Messages[0].Content.([]any)
		if !ok || len(parts) != 2 {
			t.Fatalf("expected content array, got %#v", body.Messages[0].Content)
		}
		text := parts[0].(map[string]any)
		image := parts[1].(map[string]any)
		if text["type"] != "text" || text["text"] != "describe" {
			t.Fatalf("unexpected text part: %+v", text)
		}
		if image["type"] != "image_url" {
			t.Fatalf("unexpected image part: %+v", image)
		}
		urlPart := image["image_url"].(map[string]any)
		if !strings.HasPrefix(urlPart["url"].(string), "data:image/png;base64,") {
			t.Fatalf("unexpected image url: %+v", urlPart)
		}
		writeJSON(t, w, openAIResponse{
			Choices: []openAIChoice{{Message: openAIMessage{Content: "ok"}, FinishReason: "stop"}},
			Usage:   &openAIUsage{PromptTokens: 10, CompletionTokens: 5},
		})
	}))
	defer ts.Close()
	c, err := NewClient(Config{BaseURL: ts.URL + "/v1", Model: "m", Timeout: "2s"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Chat(context.Background(), corectx.ChatRequest{
		Messages: []corectx.Message{{
			ID: "u1", Role: corectx.RoleUser, Content: "describe",
			ImageParts: []corectx.ImagePart{{ID: "a1", MimeType: "image/png", Data: []byte{0x01, 0x02}}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestChatStreamToolCallAggregation(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		chunks := []string{
			`data: {"choices":[{"delta":{"content":"Hel"}}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"calculator"}}]}}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"expression\":\"1+2\"}"}}]}}]}`,
			`data: {"choices":[{"delta":{"content":"lo"}}]}`,
			`data: {"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`,
			`data: {"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":6}}`,
			"data: [DONE]",
		}
		for _, ch := range chunks {
			_, _ = fmt.Fprintf(w, "%s\n", ch)
		}
	}))
	defer ts.Close()
	c, err := NewClient(Config{BaseURL: ts.URL + "/v1", Model: "m", Timeout: "2s"})
	if err != nil {
		t.Fatal(err)
	}
	var got string
	resp, err := c.Stream(context.Background(), corectx.ChatRequest{
		Messages: []corectx.Message{{ID: "u1", Role: corectx.RoleUser, Content: "calc"}},
	}, func(d corectx.StreamDelta) error {
		got += d.Text
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != "Hello" || resp.Content != "Hello" {
		t.Fatalf("stream content mismatch: got=%q resp=%q", got, resp.Content)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "calculator" || resp.ToolCalls[0].Arguments["expression"] != "1+2" {
		t.Fatalf("unexpected tool calls: %+v", resp.ToolCalls)
	}
	if resp.FinishReason != "tool_calls" || resp.Usage.InputTokens != 12 || resp.Usage.OutputTokens != 6 {
		t.Fatalf("unexpected finish/usage: %+v", resp)
	}
}

func TestChatHTTPErrorStructured(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "bad request"}})
	}))
	defer ts.Close()
	c, err := NewClient(Config{BaseURL: ts.URL + "/v1", Model: "m", Timeout: "2s"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Chat(context.Background(), corectx.ChatRequest{
		Messages: []corectx.Message{{ID: "u1", Role: corectx.RoleUser, Content: "hi"}},
	})
	var me *Error
	if !errors.As(err, &me) || me.Code != "MODEL_ERROR" || !strings.Contains(me.Message, "bad request") {
		t.Fatalf("expected structured model error, got %v", err)
	}
}

func TestChatInvalidToolArgumentsStructured(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, openAIResponse{
			Choices: []openAIChoice{{
				Message: openAIMessage{
					ToolCalls: []openAIToolCall{{
						ID:   "call_1",
						Type: "function",
						Function: openAIFunction{
							Name:      "calculator",
							Arguments: "not-json",
						},
					}},
				},
				FinishReason: "tool_calls",
			}},
		})
	}))
	defer ts.Close()
	c, err := NewClient(Config{BaseURL: ts.URL + "/v1", Model: "m", Timeout: "2s"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Chat(context.Background(), corectx.ChatRequest{
		Messages: []corectx.Message{{ID: "u1", Role: corectx.RoleUser, Content: "calc"}},
	})
	var me *Error
	if !errors.As(err, &me) || me.Code != "MODEL_ERROR" || !strings.Contains(me.Message, "invalid tool arguments") {
		t.Fatalf("expected invalid tool arguments error, got %v", err)
	}
}

func TestChatTimeoutStructured(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		writeJSON(t, w, openAIResponse{})
	}))
	defer ts.Close()
	c, err := NewClient(Config{BaseURL: ts.URL + "/v1", Model: "m", Timeout: "10ms"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Chat(context.Background(), corectx.ChatRequest{
		Messages: []corectx.Message{{ID: "u1", Role: corectx.RoleUser, Content: "hi"}},
	})
	var me *Error
	if !errors.As(err, &me) || me.Code != "MODEL_TIMEOUT" {
		t.Fatalf("expected structured timeout, got %v", err)
	}
}

func writeJSON(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Fatal(err)
	}
}
