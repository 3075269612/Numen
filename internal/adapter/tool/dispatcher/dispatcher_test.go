package dispatcher_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	artifactmemory "numen/internal/adapter/artifact/memory"
	"numen/internal/adapter/store/memory"
	"numen/internal/adapter/tool/dispatcher"
	"numen/internal/core/permission"
	"numen/internal/core/tool"
)

type testTool struct {
	name string
	risk tool.RiskLevel
	fn   func(ctx context.Context, input map[string]any) tool.Result
}

func (t *testTool) Name() string                { return t.name }
func (t *testTool) Risk() tool.RiskLevel        { return t.risk }
func (t *testTool) Definition() tool.Definition { return definitionFor(t.name, t.risk, nil) }
func (t *testTool) Run(ctx context.Context, input map[string]any) tool.Result {
	if t.fn != nil {
		return t.fn(ctx, input)
	}
	return tool.Success(map[string]any{"tool": t.name})
}

type typedTool struct {
	executed *bool
}

func (t *typedTool) Name() string         { return "typed" }
func (t *typedTool) Risk() tool.RiskLevel { return tool.RiskLow }
func (t *typedTool) Definition() tool.Definition {
	return tool.Definition{
		Name:        "typed",
		Description: "typed tool",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"value": map[string]any{"type": "string"},
			},
			"required": []any{"value"},
		},
		RiskLevel: tool.RiskLow,
	}
}
func (t *typedTool) Run(context.Context, map[string]any) tool.Result {
	*t.executed = true
	return tool.Success(map[string]any{"ok": true})
}

func definitionFor(name string, risk tool.RiskLevel, schema map[string]any) tool.Definition {
	if schema == nil {
		schema = map[string]any{"type": "object", "properties": map[string]any{}}
	}
	if risk == "" {
		risk = tool.RiskLow
	}
	return tool.Definition{
		Name:        name,
		Description: "test tool " + name,
		InputSchema: schema,
		RiskLevel:   risk,
	}
}

type denyAllPolicy struct{}

func (denyAllPolicy) Allowed(tool.Definition) permission.Decision {
	return permission.Decision{Allowed: false, PolicyName: "deny-all", Reason: "denied in test"}
}

type harness struct {
	d      *dispatcher.Dispatcher
	stores *memory.Stores
	reg    *tool.Registry
	arts   *artifactmemory.Store
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	m := memory.New()
	reg := tool.NewRegistry()
	arts := artifactmemory.NewStore()
	d := dispatcher.New(reg, m.Approvals, m.Traces)
	d.Executions = m.Executions
	d.Artifacts = arts
	d.PollInterval = time.Millisecond
	return &harness{d: d, stores: m, reg: reg, arts: arts}
}

func (h *harness) dispatch(req tool.Request) tool.Response {
	return h.d.Dispatch(context.Background(), req)
}

func callReq(runID, sessionID, userID string, calls ...tool.Call) tool.Request {
	return tool.Request{RunID: runID, SessionID: sessionID, UserID: userID, ToolTimeout: time.Second, Calls: calls}
}

func TestSuccessRecordsExecutionAndTrace(t *testing.T) {
	h := newHarness(t)
	if err := h.reg.Register(&testTool{name: "echo", risk: tool.RiskLow}); err != nil {
		t.Fatal(err)
	}
	resp := h.dispatch(callReq("r1", "s1", "u1", tool.Call{CallID: "c1", ToolName: "echo"}))
	if len(resp.Calls) != 1 || resp.Calls[0].Result.Status != tool.ResultSuccess {
		t.Fatalf("unexpected result: %+v", resp.Calls)
	}
	records, err := h.stores.Executions.FindByRun("r1")
	if err != nil || len(records) != 1 || records[0].Status != tool.ResultSuccess {
		t.Fatalf("execution record missing: %v %+v", err, records)
	}
	traces, _ := h.stores.Traces.ListByRun("r1")
	foundToolTrace := false
	for _, tr := range traces {
		if tr.Kind == "tool" {
			foundToolTrace = true
		}
	}
	if !foundToolTrace {
		t.Fatalf("tool trace missing: %+v", traces)
	}
}

func TestUnknownToolReturnsStructuredError(t *testing.T) {
	h := newHarness(t)
	resp := h.dispatch(callReq("r1", "s1", "u1", tool.Call{CallID: "c1", ToolName: "nope"}))
	r := resp.Calls[0].Result
	if r.Status != tool.ResultError || r.Code != tool.CodeUnknownTool {
		t.Fatalf("unknown tool should be structured ERROR: %+v", r)
	}
	rec, err := h.stores.Executions.FindByCall("c1")
	if err != nil {
		t.Fatalf("execution record missing: %v", err)
	}
	if rec.Code != tool.CodeUnknownTool {
		t.Fatalf("execution record should carry error code: %+v", rec)
	}
}

func TestSchemaViolationDoesNotExecute(t *testing.T) {
	h := newHarness(t)
	executed := false
	if err := h.reg.Register(&typedTool{executed: &executed}); err != nil {
		t.Fatal(err)
	}
	resp := h.dispatch(callReq("r1", "s1", "u1", tool.Call{CallID: "c1", ToolName: "typed", Input: map[string]any{}}))
	r := resp.Calls[0].Result
	if r.Status != tool.ResultError || r.Code != tool.CodeSchemaViolation {
		t.Fatalf("schema violation should be structured ERROR: %+v", r)
	}
	if executed {
		t.Fatal("handler must not execute on schema violation")
	}
}

func TestPermissionDeniedDoesNotExecute(t *testing.T) {
	h := newHarness(t)
	if err := h.reg.Register(&testTool{name: "echo", risk: tool.RiskLow}); err != nil {
		t.Fatal(err)
	}
	h.d.Permissions = denyAllPolicy{}
	resp := h.dispatch(callReq("r1", "s1", "u1", tool.Call{CallID: "c1", ToolName: "echo"}))
	r := resp.Calls[0].Result
	if r.Status != tool.ResultDenied || r.Code != tool.CodePermissionDenied {
		t.Fatalf("permission denial should be DENIED: %+v", r)
	}
	traces, _ := h.stores.Traces.ListByRun("r1")
	found := false
	for _, tr := range traces {
		if tr.Kind == "permission" && tr.Action == "permission_denied" {
			found = true
		}
	}
	if !found {
		t.Fatalf("permission_denied trace missing: %+v", traces)
	}
}

func TestPanicBecomesToolCrash(t *testing.T) {
	h := newHarness(t)
	if err := h.reg.Register(&testTool{name: "boom", risk: tool.RiskLow, fn: func(context.Context, map[string]any) tool.Result {
		panic("boom")
	}}); err != nil {
		t.Fatal(err)
	}
	resp := h.dispatch(callReq("r1", "s1", "u1", tool.Call{CallID: "c1", ToolName: "boom"}))
	r := resp.Calls[0].Result
	if r.Status != tool.ResultError || r.Code != tool.CodeToolCrash {
		t.Fatalf("panic should map to TOOL_CRASH: %+v", r)
	}
}

func TestTimeoutBecomesToolTimeout(t *testing.T) {
	h := newHarness(t)
	if err := h.reg.Register(&testTool{name: "slow", risk: tool.RiskLow, fn: func(ctx context.Context, _ map[string]any) tool.Result {
		select {
		case <-ctx.Done():
			return tool.Error(tool.KindTimeout, "TOOL_TIMEOUT", "ctx done")
		case <-time.After(500 * time.Millisecond):
			return tool.Success(map[string]any{})
		}
	}}); err != nil {
		t.Fatal(err)
	}
	req := callReq("r1", "s1", "u1", tool.Call{CallID: "c1", ToolName: "slow"})
	req.ToolTimeout = 20 * time.Millisecond
	resp := h.dispatch(req)
	r := resp.Calls[0].Result
	if r.Status != tool.ResultError || r.Code != tool.CodeToolTimeout {
		t.Fatalf("timeout should map to TOOL_TIMEOUT: %+v", r)
	}
}

func TestDisabledToolReturnsToolDisabled(t *testing.T) {
	h := newHarness(t)
	if err := h.reg.Register(&testTool{name: "echo", risk: tool.RiskLow}); err != nil {
		t.Fatal(err)
	}
	if err := h.reg.Register(&testTool{name: "other", risk: tool.RiskLow}); err != nil {
		t.Fatal(err)
	}
	h.d.Enablement = &tool.Enablement{User: map[string][]string{"u1": {"echo"}}}
	resp := h.dispatch(callReq("r1", "s1", "u1", tool.Call{CallID: "c1", ToolName: "other"}))
	r := resp.Calls[0].Result
	if r.Status != tool.ResultError || r.Code != tool.CodeToolDisabled {
		t.Fatalf("disabled tool should be ERROR TOOL_DISABLED: %+v", r)
	}
	traces, _ := h.stores.Traces.ListByRun("r1")
	found := false
	for _, tr := range traces {
		if tr.Kind == "permission" && tr.Action == "tool_disabled" {
			found = true
		}
	}
	if !found {
		t.Fatalf("tool_disabled trace missing: %+v", traces)
	}
}

func TestRunLevelEnablementIntersects(t *testing.T) {
	h := newHarness(t)
	if err := h.reg.Register(&testTool{name: "echo", risk: tool.RiskLow}); err != nil {
		t.Fatal(err)
	}
	if err := h.reg.Register(&testTool{name: "note", risk: tool.RiskLow}); err != nil {
		t.Fatal(err)
	}
	req := callReq("r1", "s1", "u1", tool.Call{CallID: "c1", ToolName: "echo"})
	req.EnabledTools = []string{"note"}
	resp := h.dispatch(req)
	if resp.Calls[0].Result.Code != tool.CodeToolDisabled {
		t.Fatalf("run-level list should restrict: %+v", resp.Calls[0].Result)
	}
}

func TestOversizedResultExternalizedToArtifact(t *testing.T) {
	h := newHarness(t)
	h.d.ContentBudget = 40
	if err := h.reg.Register(&testTool{name: "big", risk: tool.RiskLow, fn: func(context.Context, map[string]any) tool.Result {
		return tool.Success(map[string]any{"content": strings.Repeat("x", 500)})
	}}); err != nil {
		t.Fatal(err)
	}
	resp := h.dispatch(callReq("r1", "s1", "u1", tool.Call{CallID: "c1", ToolName: "big"}))
	r := resp.Calls[0].Result
	if r.ArtifactRef == "" || !strings.HasPrefix(r.ArtifactRef, "artifact:") {
		t.Fatalf("expected artifact ref: %+v", r)
	}
	if !strings.Contains(r.Content, "externalized") {
		t.Fatalf("preview should mention externalization: %q", r.Content)
	}
	art, err := h.arts.FindByCall("c1")
	if err != nil || strings.Count(art.Content, "x") != 500 {
		t.Fatalf("artifact missing or wrong size: %v %+v", err, art)
	}
}

func TestConcurrent100CallsProduce100Records(t *testing.T) {
	h := newHarness(t)
	if err := h.reg.Register(&testTool{name: "echo", risk: tool.RiskLow}); err != nil {
		t.Fatal(err)
	}
	calls := make([]tool.Call, 0, 100)
	for i := 0; i < 100; i++ {
		calls = append(calls, tool.Call{CallID: fmt.Sprintf("c%d", i), ToolName: "echo"})
	}
	resp := h.dispatch(callReq("r1", "s1", "u1", calls...))
	if len(resp.Calls) != 100 {
		t.Fatalf("expected 100 calls, got %d", len(resp.Calls))
	}
	records, err := h.stores.Executions.FindByRun("r1")
	if err != nil || len(records) != 100 {
		t.Fatalf("expected 100 records, got %d (%v)", len(records), err)
	}
	seen := map[string]bool{}
	for _, rec := range records {
		if seen[rec.CallID] {
			t.Fatalf("duplicate call id in records: %s", rec.CallID)
		}
		seen[rec.CallID] = true
	}
}

func TestBaselineErrorSemanticsAgainstSpec(t *testing.T) {
	h := newHarness(t)
	if err := h.reg.Register(&typedTool{executed: new(bool)}); err != nil {
		t.Fatal(err)
	}
	if err := h.reg.Register(&testTool{name: "boom", risk: tool.RiskLow, fn: func(context.Context, map[string]any) tool.Result {
		panic("boom")
	}}); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		call tool.Call
		want tool.ResultStatus
		code string
	}{
		{"unknown", tool.Call{CallID: "c1", ToolName: "missing"}, tool.ResultError, tool.CodeUnknownTool},
		{"schema", tool.Call{CallID: "c2", ToolName: "typed", Input: map[string]any{}}, tool.ResultError, tool.CodeSchemaViolation},
		{"crash", tool.Call{CallID: "c3", ToolName: "boom"}, tool.ResultError, tool.CodeToolCrash},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := h.dispatch(callReq("r1", "s1", "u1", tc.call))
			r := resp.Calls[0].Result
			if r.Status != tc.want || r.Code != tc.code {
				t.Fatalf("baseline mismatch: %+v", r)
			}
		})
	}
}

func TestExecutionRecordCarriesArgumentsAndDeniedStatus(t *testing.T) {
	h := newHarness(t)
	if err := h.reg.Register(&testTool{name: "echo", risk: tool.RiskLow}); err != nil {
		t.Fatal(err)
	}
	h.d.Permissions = denyAllPolicy{}
	resp := h.dispatch(callReq("r1", "s1", "u1", tool.Call{
		CallID: "c1", ToolName: "echo", Input: map[string]any{"x": 1},
	}))
	if resp.Calls[0].Result.Status != tool.ResultDenied {
		t.Fatalf("expected denied: %+v", resp.Calls[0].Result)
	}
	rec, err := h.stores.Executions.FindByCall("c1")
	if err != nil {
		t.Fatal(err)
	}
	if rec.Status != tool.ResultDenied || rec.Arguments["x"] != 1 || rec.ErrorMessage == "" {
		t.Fatalf("enriched denied record mismatch: %+v", rec)
	}
}

type failingExecutionStore struct{}

func (failingExecutionStore) Record(tool.ToolExecutionRecord) error {
	return fmt.Errorf("execution record write failed")
}
func (failingExecutionStore) ListAll(...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	return nil, nil
}
func (failingExecutionStore) FindByRun(string, ...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	return nil, nil
}
func (failingExecutionStore) FindBySession(string, ...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	return nil, nil
}
func (failingExecutionStore) FindByTool(string, ...tool.ToolQuery) ([]tool.ToolExecutionRecord, error) {
	return nil, nil
}
func (failingExecutionStore) FindByCall(string) (tool.ToolExecutionRecord, error) {
	return tool.ToolExecutionRecord{}, fmt.Errorf("not found")
}

func TestExecutionRecordWriteFailurePropagates(t *testing.T) {
	h := newHarness(t)
	if err := h.reg.Register(&testTool{name: "echo", risk: tool.RiskLow}); err != nil {
		t.Fatal(err)
	}
	h.d.Executions = failingExecutionStore{}
	resp := h.dispatch(callReq("r1", "s1", "u1", tool.Call{CallID: "c1", ToolName: "echo"}))
	if resp.Err == nil {
		t.Fatal("expected execution record write error")
	}
}
