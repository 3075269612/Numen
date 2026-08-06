// Package evalcli implements the optional CLI black-box evaluation driver.
package evalcli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"numen/internal/core/eval"
	"numen/internal/core/run"
)

// Driver runs golden cases through an external `numen` binary.
type Driver struct {
	Path string
	Now  func() time.Time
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

type chatData struct {
	RunID        string `json:"runId"`
	SessionID    string `json:"sessionId"`
	Status       string `json:"status"`
	FinalMessage struct {
		Content string `json:"content"`
	} `json:"finalMessage"`
	Usage struct {
		InputTokens  int `json:"inputTokens"`
		OutputTokens int `json:"outputTokens"`
	} `json:"usage"`
	ToolCalls []struct {
		CallID string         `json:"callId"`
		Name   string         `json:"name"`
		Status string         `json:"status"`
		Input  map[string]any `json:"input"`
		Result struct {
			Status  string `json:"status"`
			Message string `json:"message"`
		} `json:"result"`
	} `json:"toolCalls"`
}

type tracesData struct {
	Traces struct {
		Items []run.Trace `json:"items"`
	} `json:"traces"`
}

type reviewRecord struct {
	ReviewID     string `json:"reviewId"`
	Status       string `json:"status"`
	MemoryWrites []any  `json:"memoryWrites"`
	SkillWrites  []any  `json:"skillWrites"`
}

// Run executes one case by invoking the external CLI.
func (d *Driver) Run(ctx context.Context, c eval.GoldenCase, cfg eval.RunConfig) (eval.RunOutcome, error) {
	out := eval.RunOutcome{CaseID: c.ID}
	path := d.Path
	if path == "" {
		path = cfg.CLIPath
	}
	if path == "" {
		path = "numen"
	}
	userID := cfg.UserID
	if userID == "" {
		userID = "eval-user"
	}
	sessionID := cfg.SessionPrefix + c.ID + "-main"
	setupID := cfg.SessionPrefix + c.ID + "-setup"

	for _, msg := range c.MemorySetup {
		if _, err := d.chat(ctx, path, setupID, userID, msg, c.EnabledTools, cfg); err != nil {
			out.Error = err.Error()
			return out, err
		}
	}
	for _, msg := range c.Setup {
		if _, err := d.chat(ctx, path, sessionID, userID, msg, c.EnabledTools, cfg); err != nil {
			out.Error = err.Error()
			return out, err
		}
	}

	startedAt := d.now()
	data, err := d.chat(ctx, path, sessionID, userID, c.UserMessage, c.EnabledTools, cfg)
	if err != nil {
		out.Error = err.Error()
		return out, err
	}
	out.RunID = data.RunID
	out.SessionID = data.SessionID
	out.Status = data.Status
	out.FinalContent = data.FinalMessage.Content
	out.InputTokens = data.Usage.InputTokens
	out.OutputTokens = data.Usage.OutputTokens
	out.TotalLatencyMs = d.now().Sub(startedAt).Milliseconds()
	for _, tc := range data.ToolCalls {
		status := tc.Result.Status
		if status == "" {
			status = tc.Status
		}
		out.ToolCalls = append(out.ToolCalls, eval.ToolCallObservation{
			CallID: tc.CallID, ToolName: tc.Name, Arguments: tc.Input,
			Status: normalizeStatus(status), ErrorMessage: tc.Result.Message,
		})
	}
	if c.ExpectReview != nil {
		out.Review = d.pollReview(ctx, path, out.RunID, cfg.ReviewWait, cfg)
	}
	return out, nil
}

func (d *Driver) chat(ctx context.Context, path, session, user, message string, enabled []string, cfg eval.RunConfig) (chatData, error) {
	args := []string{"chat", "--session", session, "--user", user, "--message", message}
	if len(enabled) > 0 {
		b, _ := json.Marshal(enabled)
		args = append(args, "--enable-tools", string(b))
	}
	args = append(args, storeArgs(cfg)...)
	var env envelope
	if err := runCLI(ctx, path, &env, args...); err != nil {
		return chatData{}, err
	}
	var data chatData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return chatData{}, err
	}
	return data, nil
}

func (d *Driver) pollReview(ctx context.Context, path, runID string, wait time.Duration, cfg eval.RunConfig) *eval.ReviewObservation {
	obs := &eval.ReviewObservation{}
	if runID == "" {
		return obs
	}
	if wait <= 0 {
		wait = 8 * time.Second
	}
	seen := d.hasReviewStart(ctx, path, runID, cfg)
	deadline := d.now().Add(wait)
	for !seen && d.now().Before(deadline) {
		select {
		case <-ctx.Done():
			return obs
		case <-time.After(100 * time.Millisecond):
		}
		seen = d.hasReviewStart(ctx, path, runID, cfg)
	}
	obs.Triggered = seen
	if !seen {
		return obs
	}
	reviews := d.reviews(ctx, path, runID, cfg)
	if len(reviews) > 0 {
		obs.ReviewID = reviews[0].ReviewID
		obs.Status = reviews[0].Status
		obs.MemoryWrites = len(reviews[0].MemoryWrites)
		obs.SkillWrites = len(reviews[0].SkillWrites)
	}
	return obs
}

func (d *Driver) hasReviewStart(ctx context.Context, path, runID string, cfg eval.RunConfig) bool {
	args := append([]string{"run", "traces", runID}, storeArgs(cfg)...)
	var env envelope
	if err := runCLI(ctx, path, &env, args...); err != nil {
		return false
	}
	var data tracesData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return false
	}
	for _, tr := range data.Traces.Items {
		if tr.EventType == run.EventBackgroundReviewStarted {
			return true
		}
	}
	return false
}

func (d *Driver) reviews(ctx context.Context, path, runID string, cfg eval.RunConfig) []reviewRecord {
	args := append([]string{"reviews", "list", "--run", runID}, storeArgs(cfg)...)
	var env envelope
	if err := runCLI(ctx, path, &env, args...); err != nil {
		return nil
	}
	var data struct {
		Reviews []reviewRecord `json:"reviews"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return nil
	}
	return data.Reviews
}

func runCLI(ctx context.Context, path string, env *envelope, args ...string) error {
	cmd := exec.CommandContext(ctx, path, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("cli %s failed: %w: %s", path, err, stderr.String())
	}
	if err := json.Unmarshal(stdout.Bytes(), env); err != nil {
		return fmt.Errorf("parse cli output: %w", err)
	}
	if !env.OK {
		if env.Error != nil {
			return env.Error
		}
		return errors.New("cli command failed")
	}
	return nil
}

func storeArgs(cfg eval.RunConfig) []string {
	mode := cfg.StoreMode
	if mode == "" {
		mode = "memory"
	}
	args := []string{"--store", mode}
	if cfg.DataDir != "" {
		args = append(args, "--data-dir", cfg.DataDir)
	}
	return args
}

func normalizeStatus(s string) string {
	switch s {
	case "SUCCESS", "succeeded":
		return "success"
	case "DENIED":
		return "denied"
	case "TIMED_OUT", "timed_out":
		return "timeout"
	case "CANCELLED", "cancelled":
		return "cancelled"
	case "UNFINISHED", "unfinished":
		return "unfinished"
	default:
		if s == "" {
			return "error"
		}
		return s
	}
}

func (d *Driver) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}
