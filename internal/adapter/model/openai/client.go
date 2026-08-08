package openai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	corectx "numen/internal/core/context"
)

const defaultTimeout = 60 * time.Second

// Config describes one OpenAI-compatible model service.
type Config struct {
	Provider    string  `json:"provider"`
	BaseURL     string  `json:"baseURL"`
	Model       string  `json:"model"`
	APIKey      string  `json:"apiKey,omitempty"`
	APIKeyEnv   string  `json:"apiKeyEnv,omitempty"`
	Timeout     string  `json:"timeout,omitempty"`
	MaxTokens   int     `json:"maxTokens,omitempty"`
	Temperature float64 `json:"temperature,omitempty"`
}

// Validate checks required config fields.
func (c Config) Validate() error {
	if strings.TrimSpace(c.BaseURL) == "" {
		return fmt.Errorf("model config: baseURL required")
	}
	if strings.TrimSpace(c.Model) == "" {
		return fmt.Errorf("model config: model required")
	}
	if _, err := c.timeout(); err != nil {
		return err
	}
	return nil
}

func (c Config) timeout() (time.Duration, error) {
	if c.Timeout == "" {
		return defaultTimeout, nil
	}
	d, err := time.ParseDuration(c.Timeout)
	if err != nil {
		return 0, fmt.Errorf("model config: invalid timeout %q", c.Timeout)
	}
	return d, nil
}

func (c Config) apiKey() string {
	if c.APIKeyEnv != "" {
		if v := os.Getenv(c.APIKeyEnv); v != "" {
			return v
		}
	}
	return c.APIKey
}

// Error is a structured model adapter error.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message == "" {
		return e.Code
	}
	return e.Code + ": " + e.Message
}

// Client is an OpenAI-compatible chat completions client.
type Client struct {
	cfg  Config
	http *http.Client
}

// NewClient validates config and returns a client.
func NewClient(cfg Config) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	timeout, _ := cfg.timeout()
	return &Client{cfg: cfg, http: &http.Client{Timeout: timeout}}, nil
}

// Chat sends a non-streaming chat completions request.
func (c *Client) Chat(ctx context.Context, req corectx.ChatRequest) (corectx.ChatResponse, error) {
	body, err := c.buildRequest(req, false)
	if err != nil {
		return corectx.ChatResponse{}, err
	}
	resp, err := c.do(ctx, body)
	if err != nil {
		return corectx.ChatResponse{}, err
	}
	defer resp.Body.Close()
	if err := c.checkStatus(resp); err != nil {
		return corectx.ChatResponse{}, err
	}
	var out openAIResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return corectx.ChatResponse{}, &Error{Code: "MODEL_ERROR", Message: "decode response: " + err.Error()}
	}
	return out.toResponse()
}

// Stream sends a streaming chat completions request and forwards text deltas.
func (c *Client) Stream(ctx context.Context, req corectx.ChatRequest, onDelta corectx.StreamCallback) (corectx.ChatResponse, error) {
	body, err := c.buildRequest(req, true)
	if err != nil {
		return corectx.ChatResponse{}, err
	}
	resp, err := c.do(ctx, body)
	if err != nil {
		return corectx.ChatResponse{}, err
	}
	defer resp.Body.Close()
	if err := c.checkStatus(resp); err != nil {
		return corectx.ChatResponse{}, err
	}
	return c.readStream(ctx, resp.Body, onDelta)
}

func (c *Client) buildRequest(req corectx.ChatRequest, stream bool) ([]byte, error) {
	payload := openAIRequest{
		Model:       c.cfg.Model,
		Messages:    toOpenAIMessages(req.Messages),
		Tools:       toOpenAITools(req.Tools),
		ToolChoice:  "auto",
		MaxTokens:   c.cfg.MaxTokens,
		Temperature: c.cfg.Temperature,
		Stream:      stream,
	}
	if len(payload.Tools) == 0 {
		payload.ToolChoice = ""
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, &Error{Code: "MODEL_ERROR", Message: "encode request: " + err.Error()}
	}
	return b, nil
}

func (c *Client) do(ctx context.Context, body []byte) (*http.Response, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(), bytes.NewReader(body))
	if err != nil {
		return nil, &Error{Code: "MODEL_ERROR", Message: "build request: " + err.Error()}
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if key := c.cfg.apiKey(); key != "" {
		httpReq.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := c.http.Do(httpReq)
	if err != nil {
		var netErr net.Error
		if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
			msg := err.Error()
			if ctx.Err() != nil {
				msg = ctx.Err().Error()
			}
			return nil, &Error{Code: "MODEL_TIMEOUT", Message: msg}
		}
		return nil, &Error{Code: "MODEL_ERROR", Message: "request failed: " + err.Error()}
	}
	return resp, nil
}

func (c *Client) checkStatus(resp *http.Response) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	msg := resp.Status
	var out openAIResponse
	if data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20)); len(data) > 0 {
		_ = json.Unmarshal(data, &out)
		if out.Error != nil && out.Error.Message != "" {
			msg = out.Error.Message
		}
	}
	return &Error{Code: "MODEL_ERROR", Message: fmt.Sprintf("http %d: %s", resp.StatusCode, msg)}
}

func (c *Client) readStream(ctx context.Context, r io.Reader, onDelta corectx.StreamCallback) (corectx.ChatResponse, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var contentParts []string
	var toolCalls []openAIStreamToolCall
	finishReason := ""
	var usage *openAIUsage
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var chunk openAIResponse
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return corectx.ChatResponse{}, &Error{Code: "MODEL_ERROR", Message: "invalid stream chunk: " + err.Error()}
		}
		if chunk.Error != nil {
			return corectx.ChatResponse{}, &Error{Code: "MODEL_ERROR", Message: chunk.Error.Message}
		}
		if chunk.Usage != nil {
			usage = chunk.Usage
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		choice := chunk.Choices[0]
		delta := choice.Delta.Content
		if delta == "" {
			delta = choice.Delta.ReasoningContent
		}
		if delta != "" {
			contentParts = append(contentParts, delta)
			if onDelta != nil {
				if err := onDelta(corectx.StreamDelta{Text: delta}); err != nil {
					return corectx.ChatResponse{}, err
				}
			}
		}
		for _, tc := range choice.Delta.ToolCalls {
			toolCalls = mergeStreamToolCall(toolCalls, tc)
		}
		if choice.FinishReason != "" {
			finishReason = choice.FinishReason
		}
	}
	if err := scanner.Err(); err != nil {
		if ctx.Err() != nil {
			return corectx.ChatResponse{}, &Error{Code: "MODEL_TIMEOUT", Message: ctx.Err().Error()}
		}
		return corectx.ChatResponse{}, &Error{Code: "MODEL_ERROR", Message: "stream read: " + err.Error()}
	}
	resp := openAIResponse{
		Choices: []openAIChoice{{
			Message:      openAIMessage{Content: strings.Join(contentParts, "")},
			FinishReason: finishReason,
		}},
		Usage: usage,
	}
	resp.Choices[0].Message.ToolCalls = streamToolCallsToCore(toolCalls)
	return resp.toResponse()
}

func (c *Client) endpoint() string {
	base := strings.TrimSuffix(c.cfg.BaseURL, "/")
	switch {
	case strings.HasSuffix(base, "/chat/completions"):
		return base
	case strings.HasSuffix(base, "/v1"):
		return base + "/chat/completions"
	default:
		return base + "/v1/chat/completions"
	}
}

type openAIRequest struct {
	Model       string          `json:"model"`
	Messages    []openAIMessage `json:"messages"`
	Tools       []openAITool    `json:"tools,omitempty"`
	ToolChoice  string          `json:"tool_choice,omitempty"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Temperature float64         `json:"temperature,omitempty"`
	Stream      bool            `json:"stream"`
}

type openAIMessage struct {
	Role             string           `json:"role"`
	Content          any              `json:"content,omitempty"`
	ReasoningContent string           `json:"reasoning_content,omitempty"`
	ToolCallID       string           `json:"tool_call_id,omitempty"`
	ToolCalls        []openAIToolCall `json:"tool_calls,omitempty"`
}

type openAIContentPart struct {
	Type     string          `json:"type"`
	Text     string          `json:"text,omitempty"`
	ImageURL *openAIImageURL `json:"image_url,omitempty"`
}

type openAIImageURL struct {
	URL string `json:"url"`
}

type openAITool struct {
	Type     string             `json:"type"`
	Function openAIToolFunction `json:"function"`
}

type openAIToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type openAIToolCall struct {
	ID       string         `json:"id,omitempty"`
	Type     string         `json:"type,omitempty"`
	Function openAIFunction `json:"function"`
}

type openAIFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type openAIResponse struct {
	Choices []openAIChoice `json:"choices"`
	Usage   *openAIUsage   `json:"usage"`
	Error   *openAIError   `json:"error"`
}

type openAIChoice struct {
	Message      openAIMessage `json:"message"`
	Delta        openAIDelta   `json:"delta"`
	FinishReason string        `json:"finish_reason"`
}

type openAIDelta struct {
	Content          string                 `json:"content"`
	ReasoningContent string                 `json:"reasoning_content"`
	ToolCalls        []openAIStreamToolCall `json:"tool_calls"`
}

type openAIStreamToolCall struct {
	Index    int                   `json:"index"`
	ID       string                `json:"id"`
	Type     string                `json:"type"`
	Function *openAIStreamFunction `json:"function"`
}

type openAIStreamFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type openAIUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

type openAIError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code"`
}

func (r openAIResponse) toResponse() (corectx.ChatResponse, error) {
	resp := corectx.ChatResponse{}
	if len(r.Choices) > 0 {
		msg := r.Choices[0].Message
		if text, ok := msg.Content.(string); ok {
			resp.Content = text
		}
		if resp.Content == "" && msg.ReasoningContent != "" {
			resp.Content = msg.ReasoningContent
		}
		resp.FinishReason = r.Choices[0].FinishReason
		for _, tc := range msg.ToolCalls {
			args := map[string]any{}
			if tc.Function.Arguments != "" {
				if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
					return resp, &Error{Code: "MODEL_ERROR", Message: "invalid tool arguments: " + err.Error()}
				}
			}
			resp.ToolCalls = append(resp.ToolCalls, corectx.ToolCall{
				ID:        tc.ID,
				Name:      tc.Function.Name,
				Arguments: args,
			})
		}
	}
	if r.Usage != nil {
		resp.Usage = corectx.UsageInfo{
			InputTokens:  r.Usage.PromptTokens,
			OutputTokens: r.Usage.CompletionTokens,
		}
	}
	return resp, nil
}

func toOpenAIMessages(messages []corectx.Message) []openAIMessage {
	out := make([]openAIMessage, 0, len(messages))
	for _, m := range messages {
		om := openAIMessage{
			Role:       string(m.Role),
			ToolCallID: m.ToolCallID,
		}
		if len(m.ImageParts) > 0 {
			parts := []openAIContentPart{{Type: "text", Text: m.Content}}
			for _, img := range m.ImageParts {
				parts = append(parts, openAIContentPart{
					Type: "image_url",
					ImageURL: &openAIImageURL{
						URL: "data:" + img.MimeType + ";base64," + base64.StdEncoding.EncodeToString(img.Data),
					},
				})
			}
			om.Content = parts
		} else {
			om.Content = m.Content
		}
		for _, tc := range m.ToolCalls {
			args, _ := json.Marshal(tc.Arguments)
			om.ToolCalls = append(om.ToolCalls, openAIToolCall{
				ID:   tc.ID,
				Type: "function",
				Function: openAIFunction{
					Name:      tc.Name,
					Arguments: string(args),
				},
			})
		}
		out = append(out, om)
	}
	return out
}

func toOpenAITools(tools []corectx.ToolSpec) []openAITool {
	if len(tools) == 0 {
		return nil
	}
	out := make([]openAITool, 0, len(tools))
	for _, t := range tools {
		params := t.Parameters
		if params == nil {
			params = map[string]any{"type": "object"}
		}
		out = append(out, openAITool{
			Type: "function",
			Function: openAIToolFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  params,
			},
		})
	}
	return out
}

func mergeStreamToolCall(acc []openAIStreamToolCall, tc openAIStreamToolCall) []openAIStreamToolCall {
	if tc.ID != "" {
		for i := range acc {
			if acc[i].ID == tc.ID {
				return mergeAt(acc, i, tc)
			}
		}
	}
	if tc.Index < 0 {
		tc.Index = 0
	}
	for len(acc) <= tc.Index {
		acc = append(acc, openAIStreamToolCall{Index: len(acc)})
	}
	if acc[tc.Index].ID != "" && tc.ID != "" && acc[tc.Index].ID != tc.ID {
		acc = append(acc, openAIStreamToolCall{Index: len(acc)})
		return mergeAt(acc, len(acc)-1, tc)
	}
	return mergeAt(acc, tc.Index, tc)
}

func mergeAt(acc []openAIStreamToolCall, i int, tc openAIStreamToolCall) []openAIStreamToolCall {
	if tc.ID != "" {
		acc[i].ID = tc.ID
	}
	if tc.Type != "" {
		acc[i].Type = tc.Type
	}
	if tc.Function != nil {
		if acc[i].Function == nil {
			acc[i].Function = &openAIStreamFunction{}
		}
		if tc.Function.Name != "" {
			acc[i].Function.Name = tc.Function.Name
		}
		if tc.Function.Arguments != "" {
			acc[i].Function.Arguments += tc.Function.Arguments
		}
	}
	return acc
}

func streamToolCallsToCore(acc []openAIStreamToolCall) []openAIToolCall {
	out := make([]openAIToolCall, 0, len(acc))
	for _, tc := range acc {
		if tc.ID == "" && tc.Function == nil {
			continue
		}
		fn := openAIFunction{}
		if tc.Function != nil {
			fn.Name = tc.Function.Name
			fn.Arguments = tc.Function.Arguments
		}
		out = append(out, openAIToolCall{ID: tc.ID, Type: tc.Type, Function: fn})
	}
	return out
}
