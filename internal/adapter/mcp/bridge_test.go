package mcp_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	artifactmemory "numen/internal/adapter/artifact/memory"
	adaptermcp "numen/internal/adapter/mcp"
	"numen/internal/adapter/mcp/stdio"
	"numen/internal/adapter/store/memory"
	"numen/internal/adapter/tool/dispatcher"
	coremcp "numen/internal/core/mcp"
	"numen/internal/core/permission"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

func TestConvertProducesUnifiedDefinitions(t *testing.T) {
	b := adaptermcp.Bridge{}
	server := coremcp.ServerConfig{
		ServerID:      "demo",
		Enabled:       true,
		TransportType: coremcp.TransportHTTP,
		Prefix:        "mcp_demo_",
		ToolRiskLevel: tool.RiskMedium,
	}
	defs, err := b.Convert(server, []coremcp.ToolDescriptor{{
		RemoteName:  "Weather.Get",
		Description: "weather tool",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		RiskLevel:   tool.RiskMedium,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(defs) != 1 || defs[0].Name != "mcp_demo_weather_get" {
		t.Fatalf("unexpected definitions: %+v", defs)
	}
	if defs[0].Source != tool.SourceMCP || defs[0].RiskLevel != tool.RiskMedium {
		t.Fatalf("source/risk not preserved: %+v", defs[0])
	}
}

func TestRegisterRunsThroughGovernancePipeline(t *testing.T) {
	m := memory.New()
	reg := tool.NewRegistry()
	arts := artifactmemory.NewStore()
	server := coremcp.ServerConfig{
		ServerID:      "demo",
		Enabled:       true,
		TransportType: coremcp.TransportStdio,
		Command:       "python3",
		Prefix:        "mcp_demo_",
		ToolRiskLevel: tool.RiskMedium,
	}
	descriptors := []coremcp.ToolDescriptor{{
		RemoteName:  "weather",
		Description: "weather tool",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		RiskLevel:   tool.RiskMedium,
	}}
	if err := adaptermcp.Register(reg, server, descriptors, func(def tool.Definition) tool.Tool {
		return &stubTool{def: def}
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Get("mcp_demo_weather"); !ok {
		t.Fatal("MCP tool not registered in unified registry")
	}
	d := dispatcher.New(reg, m.Approvals, m.Traces)
	d.Executions = m.Executions
	d.Artifacts = arts
	d.PollInterval = time.Millisecond
	resp := d.Dispatch(context.Background(), tool.Request{
		RunID:     "r1",
		SessionID: "s1",
		UserID:    "u1",
		Calls:     []tool.Call{{CallID: "c1", ToolName: "mcp_demo_weather"}},
	})
	if len(resp.Calls) != 1 || resp.Calls[0].Result.Status != tool.ResultSuccess {
		t.Fatalf("MCP tool should execute through dispatcher: %+v", resp.Calls)
	}
	records, err := m.Executions.FindByRun("r1")
	if err != nil || len(records) != 1 {
		t.Fatalf("MCP call missing execution record: %v %+v", err, records)
	}
	traces, _ := m.Traces.ListByRun("r1")
	if len(traces) < 2 {
		t.Fatalf("MCP call missing traces: %+v", traces)
	}
}

func TestDisabledServerRegistersNothing(t *testing.T) {
	reg := tool.NewRegistry()
	server := coremcp.ServerConfig{
		ServerID:      "demo",
		Enabled:       false,
		TransportType: coremcp.TransportStdio,
		Command:       "python3",
		Prefix:        "mcp_demo_",
		ToolRiskLevel: tool.RiskMedium,
	}
	if err := adaptermcp.Register(reg, server, []coremcp.ToolDescriptor{{
		RemoteName:  "weather",
		Description: "weather tool",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		RiskLevel:   tool.RiskMedium,
	}}, func(tool.Definition) tool.Tool { return &stubTool{} }); err != nil {
		t.Fatal(err)
	}
	if len(reg.Names()) != 0 {
		t.Fatalf("disabled server should register nothing: %+v", reg.Names())
	}
}

func TestMcpPermissionDeniedThroughDispatcher(t *testing.T) {
	server, tr := realStdioServer(t, tool.RiskHigh)
	defer tr.Close()
	m := memory.New()
	reg := tool.NewRegistry()
	arts := artifactmemory.NewStore()
	if err := adaptermcp.RegisterFromTransport(context.Background(), reg, tr, server); err != nil {
		t.Fatal(err)
	}
	d := dispatcher.New(reg, m.Approvals, m.Traces)
	d.Executions = m.Executions
	d.Artifacts = arts
	d.Permissions = permission.NewThreshold(tool.RiskMedium, false)
	resp := d.Dispatch(context.Background(), tool.Request{
		RunID:     "r-deny",
		SessionID: "s1",
		UserID:    "u1",
		Calls:     []tool.Call{{CallID: "c-deny", ToolName: "mcp_demo_echo", Input: map[string]any{"message": "hi"}}},
	})
	if len(resp.Calls) != 1 || resp.Calls[0].Result.Status != tool.ResultDenied {
		t.Fatalf("expected DENIED MCP call: %+v", resp.Calls)
	}
	records, err := m.Executions.FindByRun("r-deny")
	if err != nil || len(records) != 1 || records[0].Status != tool.ResultDenied {
		t.Fatalf("denied call missing execution record: %v %+v", err, records)
	}
	traces, _ := m.Traces.ListByRun("r-deny")
	foundDenied := false
	for _, tr := range traces {
		if tr.EventType == run.EventPermissionDenied {
			foundDenied = true
		}
	}
	if !foundDenied {
		t.Fatalf("permission trace missing: %+v", traces)
	}
}

func TestMcpLongResultExternalizedThroughDispatcher(t *testing.T) {
	server, tr := realStdioServer(t, tool.RiskMedium)
	defer tr.Close()
	m := memory.New()
	reg := tool.NewRegistry()
	arts := artifactmemory.NewStore()
	if err := adaptermcp.RegisterFromTransport(context.Background(), reg, tr, server); err != nil {
		t.Fatal(err)
	}
	d := dispatcher.New(reg, m.Approvals, m.Traces)
	d.Executions = m.Executions
	d.Artifacts = arts
	d.ContentBudget = 64
	resp := d.Dispatch(context.Background(), tool.Request{
		RunID:     "r-long",
		SessionID: "s1",
		UserID:    "u1",
		Calls:     []tool.Call{{CallID: "c-long", ToolName: "mcp_demo_long_text", Input: map[string]any{"lines": 200}}},
	})
	if len(resp.Calls) != 1 || resp.Calls[0].Result.ArtifactRef == "" {
		t.Fatalf("expected artifact ref: %+v", resp.Calls)
	}
	art, err := arts.FindByCall("c-long")
	if err != nil || art.ArtifactID == "" {
		t.Fatalf("artifact missing: %v %+v", err, art)
	}
}

func TestMcpRetryTraceCarriesRunContext(t *testing.T) {
	server := realStdioServerConfig(t, tool.RiskMedium)
	m := memory.New()
	tr, err := stdio.New(server, m.Traces)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	reg := tool.NewRegistry()
	arts := artifactmemory.NewStore()
	if err := adaptermcp.RegisterFromTransport(context.Background(), reg, tr, server); err != nil {
		t.Fatal(err)
	}
	d := dispatcher.New(reg, m.Approvals, m.Traces)
	d.Executions = m.Executions
	d.Artifacts = arts
	resp := d.Dispatch(context.Background(), tool.Request{
		RunID:     "r-retry",
		SessionID: "s1",
		UserID:    "u1",
		Calls:     []tool.Call{{CallID: "c-retry", ToolName: "mcp_demo_fail_once", Input: map[string]any{"message": "ok"}}},
	})
	if len(resp.Calls) != 1 || resp.Calls[0].Result.Status != tool.ResultSuccess {
		t.Fatalf("expected retry success: %+v", resp.Calls)
	}
	traces, _ := m.Traces.ListByRun("r-retry")
	var retried bool
	for _, item := range traces {
		if item.EventType == run.EventMcpCallRetried && item.RunID == "r-retry" && item.SessionID == "s1" {
			retried = true
		}
	}
	if !retried {
		t.Fatalf("retry trace with run context missing: %+v", traces)
	}
}

func realStdioServer(t *testing.T, risk tool.RiskLevel) (coremcp.ServerConfig, *stdio.Transport) {
	t.Helper()
	server := realStdioServerConfig(t, risk)
	tr, err := stdio.New(server, nil)
	if err != nil {
		t.Fatal(err)
	}
	return server, tr
}

func realStdioServerConfig(t *testing.T, risk tool.RiskLevel) coremcp.ServerConfig {
	t.Helper()
	python := findPythonOrSkip(t)
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(file))))
	return coremcp.ServerConfig{
		ServerID:      "demo",
		Enabled:       true,
		TransportType: coremcp.TransportStdio,
		Command:       python,
		Args:          []string{filepath.Join(root, "testdata", "mcp", "echo_mcp_server.py")},
		Env:           []string{"NUMEN_MCP_FAIL_ONCE_STATE=" + filepath.Join(t.TempDir(), "fail_once.marker")},
		Prefix:        "mcp_demo_",
		ToolRiskLevel: risk,
		Timeout:       "10s",
	}
}

func findPythonOrSkip(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"python", "python3"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	t.Skip("python not available")
	return ""
}

type stubTool struct {
	def tool.Definition
}

func (s *stubTool) Name() string {
	if s.def.Name == "" {
		return "stub"
	}
	return s.def.Name
}
func (s *stubTool) Risk() tool.RiskLevel { return tool.RiskMedium }
func (s *stubTool) Definition() tool.Definition {
	if s.def.Name == "" {
		return tool.Definition{
			Name:        "stub",
			Description: "stub",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			RiskLevel:   tool.RiskMedium,
		}
	}
	return s.def
}
func (s *stubTool) Run(context.Context, map[string]any) tool.Result {
	return tool.Success(map[string]any{"ok": true})
}
