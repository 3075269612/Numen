package stdio

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	coremcp "numen/internal/core/mcp"
	"numen/internal/core/run"
)

// Transport is a real MCP client speaking JSON-RPC 2.0 over a stdio subprocess.
type Transport struct {
	mu     sync.Mutex
	server coremcp.ServerConfig
	traces run.TraceStore

	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	stderr bytes.Buffer
	nextID int64
}

type rpcRequest struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      int64          `json:"id,omitempty"`
	Method  string         `json:"method"`
	Params  map[string]any `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcPending struct {
	raw json.RawMessage
	err error
}

// New validates the server config and returns a stdio transport.
func New(server coremcp.ServerConfig, traces run.TraceStore) (*Transport, error) {
	if server.TransportType != coremcp.TransportStdio {
		return nil, fmt.Errorf("stdio transport requires transportType stdio")
	}
	if err := server.Validate(); err != nil {
		return nil, err
	}
	return &Transport{server: server, traces: traces}, nil
}

// ListTools connects, initializes, and returns discovered remote tools.
func (t *Transport) ListTools(ctx context.Context, server coremcp.ServerConfig) ([]coremcp.ToolDescriptor, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	ctx, cancel := t.callContext(ctx)
	defer cancel()
	if err := t.ensureConnected(ctx); err != nil {
		return nil, err
	}
	raw, err := t.roundTrip(ctx, "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	var list struct {
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("parse tools/list: %w", err)
	}
	out := make([]coremcp.ToolDescriptor, 0, len(list.Tools))
	for _, tool := range list.Tools {
		description := tool.Description
		if description == "" {
			description = tool.Name
		}
		out = append(out, coremcp.ToolDescriptor{
			RemoteName:  tool.Name,
			Description: description,
			InputSchema: tool.InputSchema,
		})
	}
	return out, nil
}

// CallTool calls a remote tool by its original MCP name. On any failure it
// reconnects and retries exactly once, as required by the feature.
func (t *Transport) CallTool(ctx context.Context, server coremcp.ServerConfig, remoteName string, input map[string]any) (map[string]any, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	var lastErr error
	for attempt := 1; attempt <= 2; attempt++ {
		callCtx, cancel := t.callContext(ctx)
		if err := t.ensureConnected(callCtx); err != nil {
			cancel()
			lastErr = err
			if attempt == 1 {
				t.traceRetry(ctx, remoteName, err)
				t.closeProcessLocked()
				continue
			}
			return nil, err
		}
		if attempt == 2 {
			t.trace(ctx, run.EventMcpReconnected, "mcp_reconnected", map[string]any{
				"serverId": t.server.ServerID,
				"tool":     remoteName,
				"attempt":  attempt,
			})
		}
		raw, err := t.roundTrip(callCtx, "tools/call", map[string]any{
			"name":      remoteName,
			"arguments": input,
		})
		cancel()
		if err == nil {
			result, parseErr := parseCallResult(raw)
			if parseErr == nil {
				return result, nil
			}
			err = parseErr
		}
		lastErr = err
		if attempt == 1 {
			t.traceRetry(ctx, remoteName, err)
		}
		t.closeProcessLocked()
	}
	return nil, fmt.Errorf("mcp call failed after retry: %w", lastErr)
}

// Close terminates the child process if one is running.
func (t *Transport) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closeProcessLocked()
	return nil
}

func (t *Transport) callContext(parent context.Context) (context.Context, context.CancelFunc) {
	timeout := t.server.StdTimeout()
	if timeout <= 0 {
		timeout = coremcp.DefaultTimeout
	}
	return context.WithTimeout(parent, timeout)
}

func (t *Transport) ensureConnected(ctx context.Context) error {
	if t.cmd != nil {
		return nil
	}
	t.stderr.Reset()
	cmd := exec.Command(t.server.Command, t.server.Args...)
	cmd.Env = append(os.Environ(), t.server.Env...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("mcp stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("mcp stdout pipe: %w", err)
	}
	cmd.Stderr = &t.stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start mcp server: %w", err)
	}
	t.cmd = cmd
	t.stdin = stdin
	t.stdout = bufio.NewReader(stdout)
	t.nextID = 1
	if err := t.initialize(ctx); err != nil {
		t.closeProcessLocked()
		return err
	}
	return nil
}

func (t *Transport) initialize(ctx context.Context) error {
	if _, err := t.roundTrip(ctx, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "numen", "version": "dev"},
	}); err != nil {
		return err
	}
	_, err := t.stdin.Write([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n"))
	return err
}

func (t *Transport) roundTrip(ctx context.Context, method string, params map[string]any) (json.RawMessage, error) {
	if t.stdin == nil || t.stdout == nil {
		return nil, errors.New("mcp transport not connected")
	}
	id := t.nextID
	t.nextID++
	body, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal mcp request: %w", err)
	}
	if _, err := t.stdin.Write(append(body, '\n')); err != nil {
		t.closeProcessLocked()
		return nil, fmt.Errorf("write mcp request: %w", err)
	}
	ch := make(chan rpcPending, 1)
	go func() {
		raw, readErr := t.readResponse(id)
		ch <- rpcPending{raw: raw, err: readErr}
	}()
	select {
	case pending := <-ch:
		return pending.raw, pending.err
	case <-ctx.Done():
		t.closeProcessLocked()
		return nil, ctx.Err()
	}
}

func (t *Transport) readResponse(id int64) (json.RawMessage, error) {
	for {
		line, err := t.stdout.ReadBytes('\n')
		if err != nil {
			return nil, fmt.Errorf("read mcp response: %w", err)
		}
		var resp rpcResponse
		if err := json.Unmarshal(bytes.TrimSpace(line), &resp); err != nil {
			continue
		}
		if resp.ID != id {
			continue
		}
		if resp.Error != nil {
			return nil, fmt.Errorf("mcp error %d: %s", resp.Error.Code, resp.Error.Message)
		}
		return resp.Result, nil
	}
}

func (t *Transport) closeProcessLocked() {
	if t.cmd != nil && t.cmd.Process != nil {
		_ = t.cmd.Process.Kill()
		_, _ = t.cmd.Process.Wait()
	}
	if t.stdin != nil {
		_ = t.stdin.Close()
	}
	t.cmd = nil
	t.stdin = nil
	t.stdout = nil
}

func (t *Transport) traceRetry(ctx context.Context, remoteName string, err error) {
	t.trace(ctx, run.EventMcpCallRetried, "mcp_call_retried", map[string]any{
		"serverId": t.server.ServerID,
		"tool":     remoteName,
		"error":    err.Error(),
	})
}

func (t *Transport) trace(ctx context.Context, eventType run.EventType, action string, detail map[string]any) {
	if t.traces == nil {
		return
	}
	rc, _ := run.RunContextFrom(ctx)
	_ = t.traces.Append(run.Trace{
		TraceID:   run.NewTraceID(),
		RunID:     rc.RunID,
		SessionID: rc.SessionID,
		UserID:    rc.UserID,
		RoleID:    rc.RoleID,
		Step:      -1,
		EventType: eventType,
		Payload:   detail,
		Kind:      "mcp",
		Action:    action,
		Detail:    detail,
		Timestamp: time.Now(),
	})
}

func parseCallResult(raw json.RawMessage) (map[string]any, error) {
	var call struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(raw, &call); err != nil {
		var generic map[string]any
		if err2 := json.Unmarshal(raw, &generic); err2 != nil {
			return nil, fmt.Errorf("parse mcp call result: %w", err)
		}
		return generic, nil
	}
	parts := make([]string, 0, len(call.Content))
	for _, item := range call.Content {
		if item.Text != "" {
			parts = append(parts, item.Text)
		}
	}
	if call.IsError {
		return nil, fmt.Errorf("mcp tool returned error: %s", strings.Join(parts, "\n"))
	}
	return map[string]any{"content": strings.Join(parts, "\n")}, nil
}
