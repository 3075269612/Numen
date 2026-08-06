// Package evalhttp implements the default REST/SSE black-box evaluation driver.
package evalhttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"strings"
	"time"

	"numen/internal/core/eval"
	"numen/internal/core/run"
)

// Driver runs golden cases against a live Numen HTTP service.
type Driver struct {
	Client *http.Client
	Now    func() time.Time
}

type streamRequest struct {
	SessionID     string   `json:"sessionId"`
	UserID        string   `json:"userId"`
	Content       string   `json:"content"`
	EnableTools   []string `json:"enableTools,omitempty"`
	MaxModelCalls int      `json:"maxModelCalls,omitempty"`
	MaxToolCalls  int      `json:"maxToolCalls,omitempty"`
}

type messagePayload struct {
	ID      string `json:"id"`
	Role    string `json:"role"`
	Content string `json:"content"`
}

type donePayload struct {
	RunID     string `json:"runId"`
	SessionID string `json:"sessionId"`
	Status    string `json:"status"`
	Usage     struct {
		InputTokens  int `json:"inputTokens"`
		OutputTokens int `json:"outputTokens"`
	} `json:"usage"`
}

type apiError struct {
	Kind    string `json:"kind"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *apiError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return e.Code
}

type envelope struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data,omitempty"`
	Error *apiError       `json:"error,omitempty"`
}

// Run executes one golden case through /v1/chat/stream and public trace APIs.
func (d *Driver) Run(ctx context.Context, c eval.GoldenCase, cfg eval.RunConfig) (eval.RunOutcome, error) {
	out := eval.RunOutcome{CaseID: c.ID}
	userID := cfg.UserID
	if userID == "" {
		userID = "eval-user"
	}
	sessionID := cfg.SessionPrefix + c.ID + "-main"
	setupID := cfg.SessionPrefix + c.ID + "-setup"

	for _, msg := range c.MemorySetup {
		if err := d.sendChat(ctx, cfg.BaseURL, setupID, userID, msg, c.EnabledTools, cfg); err != nil {
			out.Error = err.Error()
			return out, err
		}
	}
	for i, msg := range c.Setup {
		payload := messagePayload{ID: fmt.Sprintf("setup-%s-%d", c.ID, i), Role: "user", Content: msg}
		if err := d.postJSON(ctx, cfg.BaseURL, "/v1/sessions/"+neturl.PathEscape(sessionID)+"/messages", payload, nil); err != nil {
			out.Error = err.Error()
			return out, err
		}
	}

	streamed, err := d.runStream(ctx, cfg.BaseURL, sessionID, userID, c, cfg)
	if err != nil {
		streamed.Error = err.Error()
	}
	streamed.CaseID = c.ID
	streamed.SessionID = sessionID
	streamed.Traces = d.fetchTraces(ctx, cfg.BaseURL, streamed.RunID)
	if c.ExpectReview != nil {
		streamed.Review = d.pollReview(ctx, cfg.BaseURL, streamed.RunID, cfg.ReviewWait, streamed.Traces)
	}
	return streamed, err
}

func (d *Driver) runStream(ctx context.Context, baseURL, sessionID, userID string, c eval.GoldenCase, cfg eval.RunConfig) (eval.RunOutcome, error) {
	var out eval.RunOutcome
	body := streamRequest{
		SessionID:     sessionID,
		UserID:        userID,
		Content:       c.UserMessage,
		EnableTools:   c.EnabledTools,
		MaxModelCalls: cfg.MaxModelCalls,
		MaxToolCalls:  cfg.MaxToolCalls,
	}
	b, err := json.Marshal(body)
	if err != nil {
		return out, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, joinURL(baseURL, "/v1/chat/stream"), bytes.NewReader(b))
	if err != nil {
		return out, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.client().Do(req)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return out, fmt.Errorf("chat stream failed: %s", resp.Status)
	}

	startedAt := d.now()
	firstTokenAt := time.Time{}
	var doneAt time.Time
	var text strings.Builder
	var done donePayload
	var streamErr string
	callIndex := map[string]int{}

	onEvent := func(ev SSEEvent) error {
		switch ev.Event {
		case "text_delta":
			if firstTokenAt.IsZero() {
				firstTokenAt = d.now()
			}
			var p struct {
				Text string `json:"text"`
			}
			_ = json.Unmarshal(ev.Data, &p)
			text.WriteString(p.Text)
		case "tool_call":
			var p struct {
				ID        string          `json:"id"`
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			}
			_ = json.Unmarshal(ev.Data, &p)
			args := map[string]any{}
			_ = json.Unmarshal(p.Arguments, &args)
			out.ToolCalls = append(out.ToolCalls, eval.ToolCallObservation{
				CallID: p.ID, ToolName: p.Name, Arguments: args, Status: "queued",
			})
			callIndex[p.ID] = len(out.ToolCalls) - 1
		case "tool_result":
			var p struct {
				CallID   string `json:"callId"`
				ToolName string `json:"toolName"`
				Status   string `json:"status"`
				Error    string `json:"error"`
			}
			_ = json.Unmarshal(ev.Data, &p)
			if idx, ok := callIndex[p.CallID]; ok {
				out.ToolCalls[idx].Status = normalizeStatus(p.Status)
				out.ToolCalls[idx].ErrorMessage = p.Error
			} else if p.ToolName != "" {
				out.ToolCalls = append(out.ToolCalls, eval.ToolCallObservation{
					CallID: p.CallID, ToolName: p.ToolName, Status: normalizeStatus(p.Status),
					ErrorMessage: p.Error,
				})
			}
		case "done":
			_ = json.Unmarshal(ev.Data, &done)
			doneAt = d.now()
		case "error":
			var p struct {
				Code    string `json:"code"`
				Reason  string `json:"reason"`
				Message string `json:"message"`
			}
			_ = json.Unmarshal(ev.Data, &p)
			streamErr = firstNonEmpty(p.Message, p.Reason, p.Code)
		}
		return nil
	}
	if err := ParseSSE(resp.Body, onEvent); err != nil {
		return out, err
	}

	out.FinalContent = text.String()
	out.RunID = done.RunID
	if done.SessionID != "" {
		out.SessionID = done.SessionID
	}
	out.Status = done.Status
	out.InputTokens = done.Usage.InputTokens
	out.OutputTokens = done.Usage.OutputTokens
	if out.Status == "" {
		out.Status = "failed"
		if streamErr == "" {
			streamErr = "stream ended without done event"
		}
	}
	if streamErr != "" {
		out.Error = streamErr
	}
	if doneAt.IsZero() {
		doneAt = d.now()
	}
	out.TotalLatencyMs = doneAt.Sub(startedAt).Milliseconds()
	if !firstTokenAt.IsZero() {
		v := firstTokenAt.Sub(startedAt).Milliseconds()
		out.FirstTokenLatency = &v
	}
	return out, nil
}

func (d *Driver) sendChat(ctx context.Context, baseURL, sessionID, userID, content string, enabled []string, cfg eval.RunConfig) error {
	body := streamRequest{
		SessionID: sessionID, UserID: userID, Content: content,
		EnableTools: enabled, MaxModelCalls: cfg.MaxModelCalls, MaxToolCalls: cfg.MaxToolCalls,
	}
	return d.postJSON(ctx, baseURL, "/v1/chat", body, nil)
}

func (d *Driver) fetchTraces(ctx context.Context, baseURL, runID string) []eval.TraceEvent {
	if runID == "" {
		return nil
	}
	var data struct {
		RunID  string `json:"runId"`
		Traces struct {
			Items []run.Trace `json:"items"`
		} `json:"traces"`
	}
	path := "/v1/runs/" + neturl.PathEscape(runID) + "/traces?page=1&pageSize=500"
	if err := d.getJSON(ctx, baseURL, path, &data); err != nil {
		return nil
	}
	out := make([]eval.TraceEvent, 0, len(data.Traces.Items))
	for _, tr := range data.Traces.Items {
		out = append(out, eval.TraceEvent{
			EventType: string(tr.EventType),
			Payload:   tr.Payload,
			Timestamp: tr.Timestamp,
		})
	}
	return out
}

func (d *Driver) pollReview(ctx context.Context, baseURL, runID string, wait time.Duration, initial []eval.TraceEvent) *eval.ReviewObservation {
	obs := &eval.ReviewObservation{}
	if runID == "" {
		return obs
	}
	if wait <= 0 {
		wait = 8 * time.Second
	}
	seen := hasReviewStart(initial)
	deadline := d.now().Add(wait)
	for !seen && d.now().Before(deadline) {
		select {
		case <-ctx.Done():
			return obs
		case <-time.After(100 * time.Millisecond):
		}
		seen = hasReviewStart(d.fetchTraces(ctx, baseURL, runID))
	}
	obs.Triggered = seen
	if !seen {
		return obs
	}
	reviews := d.fetchReviews(ctx, baseURL, runID)
	if len(reviews) > 0 {
		obs.ReviewID = reviews[0].ReviewID
		obs.Status = reviews[0].Status
		obs.MemoryWrites = len(reviews[0].MemoryWrites)
		obs.SkillWrites = len(reviews[0].SkillWrites)
	}
	return obs
}

type reviewRecord struct {
	ReviewID     string `json:"reviewId"`
	Status       string `json:"status"`
	MemoryWrites []any  `json:"memoryWrites"`
	SkillWrites  []any  `json:"skillWrites"`
}

func (d *Driver) fetchReviews(ctx context.Context, baseURL, runID string) []reviewRecord {
	var data struct {
		Reviews []reviewRecord `json:"reviews"`
	}
	if err := d.getJSON(ctx, baseURL, "/v1/reviews?runId="+neturl.QueryEscape(runID), &data); err != nil {
		return nil
	}
	return data.Reviews
}

// Snapshot captures agent version and toolset metadata from the public API.
func (d *Driver) Snapshot(ctx context.Context, baseURL string) eval.Snapshot {
	s := eval.Snapshot{Recorded: true}
	var ver struct {
		Version   string `json:"version"`
		Model     string `json:"model"`
		StoreMode string `json:"storeMode"`
	}
	if err := d.getJSON(ctx, baseURL, "/v1/version", &ver); err == nil {
		s.AgentVersion = ver.Version
		s.Model = ver.Model
		s.KeyConfig = map[string]string{"storeMode": ver.StoreMode}
	}
	var tools struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := d.getJSON(ctx, baseURL, "/v1/tools", &tools); err == nil {
		for _, t := range tools.Tools {
			s.Tools = append(s.Tools, t.Name)
		}
	}
	if s.AgentVersion == "" && len(s.Tools) == 0 {
		s.Recorded = false
	}
	return s
}

func (d *Driver) getJSON(ctx context.Context, baseURL, path string, out any) error {
	return d.do(ctx, http.MethodGet, joinURL(baseURL, path), nil, out)
}

func (d *Driver) postJSON(ctx context.Context, baseURL, path string, body any, out any) error {
	return d.do(ctx, http.MethodPost, joinURL(baseURL, path), body, out)
}

func (d *Driver) do(ctx context.Context, method, url string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var env envelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return err
	}
	if !env.OK {
		if env.Error != nil {
			return env.Error
		}
		return errors.New("api request failed")
	}
	if out != nil && len(env.Data) > 0 {
		return json.Unmarshal(env.Data, out)
	}
	return nil
}

func (d *Driver) client() *http.Client {
	if d.Client == nil {
		return http.DefaultClient
	}
	return d.Client
}

func (d *Driver) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func joinURL(base, path string) string {
	return strings.TrimRight(base, "/") + path
}

func normalizeStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "success", "succeeded", "ok":
		return "success"
	case "denied", "permission_denied":
		return "denied"
	case "timeout", "timed_out":
		return "timeout"
	case "cancelled", "canceled":
		return "cancelled"
	case "unfinished":
		return "unfinished"
	default:
		if s == "" {
			return "error"
		}
		return strings.ToLower(s)
	}
}

func hasReviewStart(traces []eval.TraceEvent) bool {
	for _, tr := range traces {
		if tr.EventType == string(run.EventBackgroundReviewStarted) {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
